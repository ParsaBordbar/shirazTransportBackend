package services

import (
	"fmt"
	"math"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// StationNeighbors describes what is directly reachable from a station: the
// previous and next stop on its own line plus any interchange partners.
func StationNeighbors(stationID string) (*models.StationNeighbors, error) {
	s, ok := store.StationByID(stationID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", stationID)
	}

	line := store.StationsOnLine(s.LineID)
	idx, _ := store.IndexOnLine(s.ID)

	out := &models.StationNeighbors{
		Station:     s,
		Interchange: []models.RichStation{},
		IsTerminus:  idx == 0 || idx == len(line)-1,
	}
	if idx > 0 {
		prev := line[idx-1]
		out.Previous = &prev
	}
	if idx < len(line)-1 {
		next := line[idx+1]
		out.Next = &next
	}
	for _, pid := range store.PartnersOf(s.ID) {
		if p, ok := store.StationByID(pid); ok {
			out.Interchange = append(out.Interchange, p)
		}
	}
	return out, nil
}

// networkStats caches the computed figures; they are a pure function of the
// embedded datasets, so they only change when the binary is rebuilt.
var networkStats memo[models.NetworkStats]

// NetworkStatistics computes network-wide and per-line figures from the station
// dataset rather than restating the hand-maintained numbers in networkInfo.json.
// The result is shared and must be treated as read-only.
func NetworkStatistics() models.NetworkStats {
	return networkStats.get(computeNetworkStatistics)
}

func computeNetworkStatistics() models.NetworkStats {
	all := store.AllStations()

	stats := models.NetworkStats{
		Stations:     len(all),
		Interchanges: len(store.Interchanges()),
		Lines:        len(configs.MetroLines.Lines),
		FareProducts: len(configs.MetroFares.Fares),
		BoundingBox:  boundingBox(store.OperationalStations()),
	}

	landmarks := map[string]bool{}
	neighborhoods := map[string]bool{}
	for _, s := range all {
		if s.Wheelchair == "yes" {
			stats.WheelchairAccessible++
		}
		for _, l := range s.Landmarks {
			landmarks[l] = true
		}
		for _, n := range s.Neighborhoods {
			neighborhoods[n] = true
		}
	}
	stats.Landmarks = len(landmarks)
	stats.Neighborhoods = len(neighborhoods)

	stats.Currency = configs.MetroFares.Currency
	first := true
	for _, f := range configs.MetroFares.Fares {
		if !isSingleJourneyFare(f) || (!first && f.Price >= stats.CheapestFare) {
			continue
		}
		first = false
		stats.CheapestFare = f.Price
		stats.CheapestFareToman = 0
		if f.PriceToman != nil {
			stats.CheapestFareToman = *f.PriceToman
		}
	}

	for _, lineID := range store.LineIDs() {
		stations := store.StationsOnLine(lineID)
		if len(stations) == 0 {
			continue
		}

		ls := models.LineStats{
			LineID:   lineID,
			Stations: len(stations),
		}
		if l, ok := store.LineByID(lineID); ok {
			ls.NameEn = l.NameEn
			ls.Status = l.Status
			ls.LengthKm = l.LengthKm
			if l.Status == "operational" {
				stats.OperationalLines++
				stats.OperationalStations += len(store.OpenStationsOnLine(lineID))
			}
		}
		for _, s := range stations {
			if s.Interchange {
				ls.Interchanges++
			}
		}

		stats.TotalLengthKm += ls.LengthKm
		if !store.IsOperational(lineID) {
			stats.PerLine = append(stats.PerLine, ls)
			continue
		}
		// Timings describe the service a rider gets: terminus to terminus over
		// the stops trains make, not over stations still being built.
		stations = store.OpenStationsOnLine(lineID)
		if len(stations) == 0 {
			stats.PerLine = append(stats.PerLine, ls)
			continue
		}
		first, _ := store.IndexOnLine(stations[0].ID)
		last, _ := store.IndexOnLine(stations[len(stations)-1].ID)
		ls.EndToEndMinutes = store.TravelMinutes(lineID, first, last)
		hops := len(stations) - 1
		if hops > 0 {
			ls.AvgHopMinutes = round2(float64(ls.EndToEndMinutes) / float64(hops))

			meters := 0.0
			for i := 1; i < len(stations); i++ {
				meters += utils.HaversineMeters(
					stations[i-1].Lat, stations[i-1].Lon,
					stations[i].Lat, stations[i].Lon,
				)
			}
			ls.AvgStationSpacingM = int(meters/float64(hops) + 0.5)
		}

		stats.PerLine = append(stats.PerLine, ls)
	}

	stats.TotalLengthKm = round2(stats.TotalLengthKm)
	stats.NetworkSpanKm = round2(utils.HaversineMeters(
		stats.BoundingBox.MinLat, stats.BoundingBox.MinLon,
		stats.BoundingBox.MaxLat, stats.BoundingBox.MaxLon,
	) / 1000)

	return stats
}

func boundingBox(stations []models.RichStation) models.NetworkBoundingBox {
	if len(stations) == 0 {
		return models.NetworkBoundingBox{}
	}
	bb := models.NetworkBoundingBox{
		MinLat: stations[0].Lat, MaxLat: stations[0].Lat,
		MinLon: stations[0].Lon, MaxLon: stations[0].Lon,
	}
	for _, s := range stations[1:] {
		bb.MinLat = math.Min(bb.MinLat, s.Lat)
		bb.MaxLat = math.Max(bb.MaxLat, s.Lat)
		bb.MinLon = math.Min(bb.MinLon, s.Lon)
		bb.MaxLon = math.Max(bb.MaxLon, s.Lon)
	}
	return bb
}
