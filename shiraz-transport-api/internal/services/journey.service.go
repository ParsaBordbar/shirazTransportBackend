package services

import (
	"fmt"
	"sort"

	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// /trip used to require two station IDs, which meant every client had to run
// its own "which station is nearest?" step first — and then usually got it
// wrong, because the nearest station is not always the one that gives the
// fastest journey. A station 300 m further away on the right line beats a
// closer one that forces a transfer.
//
// PlanJourney takes coordinates, considers the few nearest stations at each
// end, and picks the pair with the lowest walk + ride + walk total.

const (
	// defaultMaxWalkMeters is the radius searched for a boarding station. Past
	// roughly this distance the metro stops being the sensible way to make the
	// trip at all.
	defaultMaxWalkMeters = 2000
	// endpointCandidates is how many stations per end are tried. Every pair is
	// a cached PlanTrip lookup, so 3×3 costs nine map hits, not nine Dijkstras.
	endpointCandidates = 3
)

// Endpoint is one end of a journey: either a known station or a coordinate.
type Endpoint struct {
	StationID string
	Lat       float64
	Lon       float64
	HasCoords bool
}

// StationEndpoint builds an endpoint from a station ID.
func StationEndpoint(id string) Endpoint { return Endpoint{StationID: id} }

// CoordEndpoint builds an endpoint from a lat/lon pair.
func CoordEndpoint(lat, lon float64) Endpoint {
	return Endpoint{Lat: lat, Lon: lon, HasCoords: true}
}

// PlanJourney plans between two endpoints, either of which may be a coordinate.
// The embedded TripPlan is the shared cached value and must be treated as
// read-only; the walking legs are freshly built per call.
func PlanJourney(from, to Endpoint, opts TripOptions, maxWalkMeters int) (*models.TripResponse, error) {
	if maxWalkMeters <= 0 {
		maxWalkMeters = defaultMaxWalkMeters
	}

	origins, err := candidateStations(from, opts, maxWalkMeters, "origin")
	if err != nil {
		return nil, err
	}
	dests, err := candidateStations(to, opts, maxWalkMeters, "destination")
	if err != nil {
		return nil, err
	}

	// Candidates are nearest-first, so equal heads mean both ends are closest to
	// the same station: the ride would end where it started and the rider walks
	// the same distance either way.
	if sameStation(origins[0].station.ID, dests[0].station.ID) {
		return nil, fmt.Errorf("both points are closest to %s (%s); walking is the better option",
			origins[0].station.ID, origins[0].station.NameEn)
	}

	var (
		best      *models.TripResponse
		bestTotal = -1
		sameStop  bool
	)

	for _, o := range origins {
		for _, d := range dests {
			if sameStation(o.station.ID, d.station.ID) {
				// Both ends sit at the same station: there is no ride to plan.
				sameStop = true
				continue
			}
			plan, err := PlanTripWith(o.station.ID, d.station.ID, opts)
			if err != nil {
				continue
			}
			total := o.walkMinutes + plan.TotalMinutes + d.walkMinutes
			if bestTotal >= 0 && total >= bestTotal {
				continue
			}
			resp := &models.TripResponse{
				TripPlan:          *plan,
				WheelchairRoute:   opts.Wheelchair,
				WalkMinutes:       o.walkMinutes + d.walkMinutes,
				DoorToDoorMinutes: total,
			}
			// A candidate can be the far side of an interchange from where the ride
			// starts. For a rider arriving on foot, the end of the journey is the
			// record they actually use, so the walk and the plan name the same one.
			if from.HasCoords {
				s := boardingStation(plan, o.station)
				leg := walkLeg(from.Lat, from.Lon, s, true)
				resp.WalkToOrigin = &leg
				resp.Origin, resp.OriginName, resp.OriginNameFa = s.ID, s.NameEn, s.Name
			}
			if to.HasCoords {
				s := alightingStation(plan, d.station)
				leg := walkLeg(to.Lat, to.Lon, s, false)
				resp.WalkFromDest = &leg
				resp.Destination, resp.DestinationName, resp.DestinationNameFa = s.ID, s.NameEn, s.Name
			}
			best, bestTotal = resp, total
		}
	}

	// Two nearby points can produce a plan whose walk dwarfs its ride. Saying so
	// is more useful than returning a technically-optimal one-stop hop that
	// nobody would make.
	if best != nil && from.HasCoords && to.HasCoords {
		direct := walkMinutes(utils.HaversineMeters(from.Lat, from.Lon, to.Lat, to.Lon))
		if direct <= best.DoorToDoorMinutes {
			best.Note = fmt.Sprintf("walking the whole way takes about %d minutes — less than this journey", direct)
		}
	}

	if best == nil {
		if sameStop {
			return nil, fmt.Errorf("both points are closest to the same station; walking is the better option")
		}
		if opts.Wheelchair {
			return nil, fmt.Errorf("no step-free route connects the nearest stations to those points")
		}
		return nil, fmt.Errorf("no route connects the nearest stations to those points")
	}
	return best, nil
}

func boardingStation(plan *models.TripPlan, fallback models.RichStation) models.RichStation {
	if len(plan.Steps) > 0 {
		if s, ok := stationByID(plan.Steps[0].From); ok {
			return s
		}
	}
	return fallback
}

func alightingStation(plan *models.TripPlan, fallback models.RichStation) models.RichStation {
	if len(plan.Steps) > 0 {
		if s, ok := stationByID(plan.Steps[len(plan.Steps)-1].To); ok {
			return s
		}
	}
	return fallback
}

// candidate is one possible boarding or alighting station with the walk it costs.
type candidate struct {
	station     models.RichStation
	walkMinutes int
}

// candidateStations returns the stations worth trying for one end of a journey:
// exactly one for a station ID, or the nearest few for a coordinate.
func candidateStations(e Endpoint, opts TripOptions, maxWalkMeters int, label string) ([]candidate, error) {
	if !e.HasCoords {
		s, err := openStation(e.StationID)
		if err != nil {
			return nil, err
		}
		if opts.Wheelchair && !stepFree(s.ID) {
			return nil, fmt.Errorf("%s %s (%s) is not step-free: wheelchair access is %q", label, s.ID, s.NameEn, s.Wheelchair)
		}
		return []candidate{{station: s}}, nil
	}

	if e.Lat < -90 || e.Lat > 90 || e.Lon < -180 || e.Lon > 180 {
		return nil, fmt.Errorf("%s coordinates are out of range", label)
	}

	type scored struct {
		s models.RichStation
		d float64
	}
	var near []scored
	for _, s := range store.OperationalStations() {
		if opts.Wheelchair && s.Wheelchair != "yes" {
			continue
		}
		d := utils.HaversineMeters(e.Lat, e.Lon, s.Lat, s.Lon)
		if d > float64(maxWalkMeters) {
			continue
		}
		near = append(near, scored{s, d})
	}
	if len(near) == 0 {
		if opts.Wheelchair {
			return nil, fmt.Errorf("no step-free station within %dm of the %s", maxWalkMeters, label)
		}
		return nil, fmt.Errorf("no station within %dm of the %s", maxWalkMeters, label)
	}

	sort.SliceStable(near, func(i, j int) bool { return near[i].d < near[j].d })
	if len(near) > endpointCandidates {
		near = near[:endpointCandidates]
	}

	out := make([]candidate, 0, len(near))
	for _, n := range near {
		out = append(out, candidate{station: n.s, walkMinutes: walkMinutes(n.d)})
	}
	return out, nil
}

// walkLeg describes one on-foot end of the journey. toStation flips the bearing
// so it always points the way the rider actually walks.
func walkLeg(lat, lon float64, s models.RichStation, toStation bool) models.WalkLeg {
	d := utils.HaversineMeters(lat, lon, s.Lat, s.Lon)
	fromLat, fromLon, destLat, destLon := lat, lon, s.Lat, s.Lon
	if !toStation {
		fromLat, fromLon, destLat, destLon = s.Lat, s.Lon, lat, lon
	}
	bearing := utils.CompassBearing(fromLat, fromLon, destLat, destLon)

	return models.WalkLeg{
		FromLat:          fromLat,
		FromLon:          fromLon,
		ToLat:            destLat,
		ToLon:            destLon,
		StationID:        s.ID,
		StationName:      s.NameEn,
		StationNameFa:    s.Name,
		DistanceMeters:   int(d + 0.5),
		Minutes:          walkMinutes(d),
		BearingDegrees:   int(bearing + 0.5),
		CompassDirection: utils.CompassPoint(bearing),
	}
}

func walkMinutes(meters float64) int {
	return int(meters/walkingMetersPerMinute + 0.5)
}
