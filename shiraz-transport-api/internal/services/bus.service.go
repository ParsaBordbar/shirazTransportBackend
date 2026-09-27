package services

import (
	"container/heap"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

func BusRoutesIndex(stop string) (models.BusRoutesResponse, error) {
	src := store.BusRoutes()
	var keep map[string]bool
	if stop != "" {
		s, err := ResolveBusStop(stop)
		if err != nil {
			return models.BusRoutesResponse{}, err
		}
		keep = make(map[string]bool, len(s.Routes))
		for _, id := range s.Routes {
			keep[id] = true
		}
	}
	out := make([]models.BusRouteSummary, 0, len(src))
	for _, r := range src {
		if keep != nil && !keep[r.ID] {
			continue
		}
		out = append(out, models.BusRouteSummary{
			ID: r.ID, Code: r.Code, Name: r.Name, NameEn: r.NameEn,
			From: r.From, To: r.To, Source: r.Source, LengthKm: r.LengthKm,
			StopCount: r.StopCount, MetroStations: r.MetroStations,
		})
	}
	p := configs.BusRoutes
	return models.BusRoutesResponse{
		Source: p.Source, SourceEn: p.SourceEn, LastUpdated: p.LastUpdated, Notes: p.Notes,
		Count: len(out), Routes: out,
	}, nil
}

func SearchBusStops(query string, limit int) models.BusStopsResponse {
	var stops []models.BusStopInfo
	if strings.TrimSpace(query) == "" {
		stops = store.BusStops()
	} else {
		stops = matchBusStops(query)
	}
	if limit > 0 && len(stops) > limit {
		stops = stops[:limit]
	}
	return models.BusStopsResponse{Query: query, Count: len(stops), Stops: stops}
}

func matchBusStops(query string) []models.BusStopInfo {
	q := store.BusStopKey(query)
	if q == "" {
		return nil
	}
	var tiers [3][]models.BusStopInfo
	for _, s := range store.BusStops() {
		best := -1
		for _, name := range append([]string{s.Name}, s.Aliases...) {
			k := store.BusStopKey(name)
			tier := -1
			switch {
			case k == q:
				tier = 0
			case strings.HasPrefix(k, q):
				tier = 1
			case strings.Contains(k, q):
				tier = 2
			}
			if tier >= 0 && (best < 0 || tier < best) {
				best = tier
			}
		}
		if best >= 0 {
			tiers[best] = append(tiers[best], s)
		}
	}
	return append(append(tiers[0], tiers[1]...), tiers[2]...)
}

func BusMetroConnections() []models.BusMetroConnection {
	out := []models.BusMetroConnection{}
	for _, s := range store.AllStations() {
		c, ok := BusAtMetroStation(s.ID)
		if ok && len(c.Stops) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// busLinkRadiusMeters is how far from a metro station a located bus stop may
// stand and still count as serving it.
const busLinkRadiusMeters = 400

const (
	busLinkVerified = "verified"
	busLinkNearby   = "nearby"
)

var busAtMetro keyedMemo[models.BusMetroConnection]

func stationLocated(s models.RichStation) bool { return s.Lat != 0 || s.Lon != 0 }

// BusAtMetroStation lists the bus stops serving a metro station: the
// hand-verified ones first, then every located stop within
// busLinkRadiusMeters, nearest first. The result is shared; treat as read-only.
func BusAtMetroStation(stationID string) (models.BusMetroConnection, bool) {
	if _, ok := store.StationByID(stationID); !ok {
		return models.BusMetroConnection{}, false
	}
	return busAtMetro.get(stationID, computeBusAtMetro), true
}

func computeBusAtMetro(stationID string) models.BusMetroConnection {
	st, _ := store.StationByID(stationID)
	out := models.BusMetroConnection{Station: st, RadiusMeters: busLinkRadiusMeters, Stops: []models.BusMetroStop{}, Routes: []string{}}
	seen := map[string]bool{}
	routes := map[string]bool{}

	add := func(s models.BusStopInfo, link string, d float64) {
		seen[s.ID] = true
		m := models.BusMetroStop{BusStopInfo: s, Link: link}
		if d >= 0 {
			m.DistanceMeters = int(d + 0.5)
			m.WalkingMinutes = int(d/walkingMetersPerMinute + 0.5)
		}
		out.Stops = append(out.Stops, m)
		for _, r := range s.Routes {
			routes[r] = true
		}
	}

	for _, id := range store.BusStopsAtMetro(stationID) {
		s, ok := store.BusStopByID(id)
		if !ok {
			continue
		}
		d := -1.0
		if s.Located() && stationLocated(st) {
			d = utils.HaversineMeters(st.Lat, st.Lon, s.Lat, s.Lon)
		}
		add(s, busLinkVerified, d)
	}

	if stationLocated(st) {
		type near struct {
			s models.BusStopInfo
			d float64
		}
		var found []near
		for _, s := range store.BusStops() {
			if seen[s.ID] || !s.Located() {
				continue
			}
			if d := utils.HaversineMeters(st.Lat, st.Lon, s.Lat, s.Lon); d <= busLinkRadiusMeters {
				found = append(found, near{s, d})
			}
		}
		sort.SliceStable(found, func(i, j int) bool { return found[i].d < found[j].d })
		for _, n := range found {
			add(n.s, busLinkNearby, n.d)
		}
	}

	for r := range routes {
		out.Routes = append(out.Routes, r)
	}
	sortRouteIDs(out.Routes)
	return out
}

// sortRouteIDs orders route numbers numerically where they parse, so "9" comes
// before "16" and "96".
func sortRouteIDs(ids []string) {
	sort.SliceStable(ids, func(i, j int) bool {
		a, errA := strconv.Atoi(ids[i])
		b, errB := strconv.Atoi(ids[j])
		if errA == nil && errB == nil {
			return a < b
		}
		if (errA == nil) != (errB == nil) {
			return errA == nil
		}
		return ids[i] < ids[j]
	})
}

var (
	ErrBusStopUnknown   = errors.New("no bus stop matches")
	ErrBusStopAmbiguous = errors.New("several bus stops match")
	ErrBusSameStop      = errors.New("origin and destination are the same stop")
	ErrBusUnreachable   = errors.New("no bus itinerary connects these stops")
)

type BusStopMatchError struct {
	Err        error
	Query      string
	Candidates []models.BusStopInfo
}

func (e *BusStopMatchError) Error() string {
	if len(e.Candidates) == 0 {
		return fmt.Sprintf("%v %q", e.Err, e.Query)
	}
	names := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		names[i] = c.ID + " " + c.Name
	}
	return fmt.Sprintf("%v %q: %s", e.Err, e.Query, strings.Join(names, ", "))
}
func (e *BusStopMatchError) Unwrap() error { return e.Err }

func ResolveBusStop(input string) (models.BusStopInfo, error) {
	q := strings.TrimSpace(input)
	if q == "" {
		return models.BusStopInfo{}, &BusStopMatchError{Err: ErrBusStopUnknown, Query: input}
	}
	if s, ok := store.BusStopByID(q); ok {
		return s, nil
	}
	if s, ok := store.BusStopByID(strings.ToUpper(q)); ok {
		return s, nil
	}
	if s, ok := store.BusStopByName(q); ok {
		return s, nil
	}
	hits := matchBusStops(q)
	switch len(hits) {
	case 0:
		return models.BusStopInfo{}, &BusStopMatchError{Err: ErrBusStopUnknown, Query: q}
	case 1:
		return hits[0], nil
	}
	if len(hits) > 5 {
		hits = hits[:5]
	}
	return models.BusStopInfo{}, &BusStopMatchError{Err: ErrBusStopAmbiguous, Query: q, Candidates: hits}
}

const busTransferCost = 1000

type busState struct {
	route string
	idx   int
}

type busItem struct {
	state busState
	cost  int
}

type busQueue []busItem

func (q busQueue) Len() int           { return len(q) }
func (q busQueue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q busQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *busQueue) Push(x any)        { *q = append(*q, x.(busItem)) }
func (q *busQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

var busPositions memo[map[string][]busState]

func buildBusPositions() map[string][]busState {
	out := map[string][]busState{}
	for _, r := range store.BusRoutes() {
		for i, id := range store.BusRouteStopIDs(r.ID) {
			out[id] = append(out[id], busState{r.ID, i})
		}
	}
	return out
}

func PlanBusTrip(from, to string) (models.BusTrip, error) {
	origin, err := ResolveBusStop(from)
	if err != nil {
		return models.BusTrip{}, err
	}
	dest, err := ResolveBusStop(to)
	if err != nil {
		return models.BusTrip{}, err
	}
	if origin.ID == dest.ID {
		return models.BusTrip{}, ErrBusSameStop
	}

	positions := busPositions.get(buildBusPositions)
	dist := map[busState]int{}
	prev := map[busState]busState{}
	start := map[busState]bool{}
	pq := &busQueue{}
	for _, s := range positions[origin.ID] {
		dist[s] = 0
		start[s] = true
		heap.Push(pq, busItem{s, 0})
	}

	var goal busState
	found := false
	for pq.Len() > 0 {
		it := heap.Pop(pq).(busItem)
		if d, ok := dist[it.state]; ok && it.cost > d {
			continue
		}
		ids := store.BusRouteStopIDs(it.state.route)
		here := ids[it.state.idx]
		if here == dest.ID {
			goal, found = it.state, true
			break
		}
		relax := func(next busState, cost int) {
			if d, ok := dist[next]; !ok || cost < d {
				dist[next] = cost
				prev[next] = it.state
				heap.Push(pq, busItem{next, cost})
			}
		}
		if it.state.idx+1 < len(ids) {
			relax(busState{it.state.route, it.state.idx + 1}, it.cost+1)
		}
		if it.state.idx > 0 {
			relax(busState{it.state.route, it.state.idx - 1}, it.cost+1)
		}
		for _, other := range positions[here] {
			if other.route != it.state.route {
				relax(other, it.cost+busTransferCost)
			}
		}
	}
	if !found {
		return models.BusTrip{}, ErrBusUnreachable
	}

	var path []busState
	for s := goal; ; s = prev[s] {
		path = append(path, s)
		if start[s] {
			break
		}
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}

	ref := func(s busState) models.BusStopRef {
		st, _ := store.BusStopByID(store.BusRouteStopIDs(s.route)[s.idx])
		return models.BusStopRef{ID: st.ID, Name: st.Name, Lat: st.Lat, Lon: st.Lon}
	}
	trip := models.BusTrip{
		From: models.BusStopRef{ID: origin.ID, Name: origin.Name, Lat: origin.Lat, Lon: origin.Lon},
		To:   models.BusStopRef{ID: dest.ID, Name: dest.Name, Lat: dest.Lat, Lon: dest.Lon},
		Legs: []models.BusTripLeg{},
	}
	var leg *models.BusTripLeg
	for _, s := range path {
		if leg == nil || s.route != leg.RouteID {
			if leg != nil {
				trip.Legs = append(trip.Legs, *leg)
			}
			r, _ := store.BusRouteByID(s.route)
			leg = &models.BusTripLeg{RouteID: r.ID, RouteName: r.Name}
		}
		leg.Stops = append(leg.Stops, ref(s))
	}
	if leg != nil {
		trip.Legs = append(trip.Legs, *leg)
	}
	if n := len(trip.Legs); n > 0 && len(trip.Legs[n-1].Stops) < 2 {
		trip.Legs = trip.Legs[:n-1]
	}
	trip.Transfers = len(trip.Legs) - 1
	// Every leg must be measurable for the total to mean anything.
	total, complete := 0.0, true
	for i := range trip.Legs {
		d := legDistanceKm(trip.Legs[i].Stops)
		trip.Legs[i].DistanceKm = d
		if d == 0 {
			complete = false
		}
		total += d
	}
	if complete {
		trip.DistanceKm = float64(int(total*100+0.5)) / 100
	}
	return trip, nil
}
