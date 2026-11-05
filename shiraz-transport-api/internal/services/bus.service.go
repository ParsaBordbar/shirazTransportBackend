package services

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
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
	for i, s := range store.BusStops() {
		best := -1
		for _, k := range store.BusStopKeys(i) {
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
	return slices.Concat(tiers[0], tiers[1], tiers[2])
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
		if s.Located() && store.Located(st) {
			d = utils.HaversineMeters(st.Lat, st.Lon, s.Lat, s.Lon)
		}
		add(s, busLinkVerified, d)
	}

	if store.Located(st) {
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
		slices.SortStableFunc(found, func(a, b near) int { return cmp.Compare(a.d, b.d) })
		for _, n := range found {
			add(n.s, busLinkNearby, n.d)
		}
	}

	for r := range routes {
		out.Routes = append(out.Routes, r)
	}
	store.SortBusRouteIDs(out.Routes)
	return out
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

// busState is one route position: a rider on that route at that stop. Positions are
// numbered densely across all routes, so the search can use slices where it would
// otherwise hash a (route, position) pair on every relaxation.
type busState = int32

// busGraph is the search space of the bus network, derived once per store generation.
type busGraph struct {
	route []int32    // state -> index into routeIDs
	stop  []string   // state -> stop ID
	first []busState // route index -> its first state
	count []int32    // route index -> how many states it has
	at    map[string][]busState
	ids   []string // route index -> route ID
}

var busGraphMemo memo[*busGraph]

func buildBusGraph() *busGraph {
	routes := store.BusRoutes()
	g := &busGraph{
		first: make([]busState, len(routes)),
		count: make([]int32, len(routes)),
		ids:   make([]string, len(routes)),
		at:    map[string][]busState{},
	}
	for ri, r := range routes {
		stops := store.BusRouteStopIDs(r.ID)
		g.ids[ri] = r.ID
		g.first[ri] = busState(len(g.stop))
		g.count[ri] = int32(len(stops))
		for _, id := range stops {
			g.at[id] = append(g.at[id], busState(len(g.stop)))
			g.stop = append(g.stop, id)
			g.route = append(g.route, int32(ri))
		}
	}
	return g
}

// busItem and busQueue are a binary min-heap of frontier states. It is written out
// rather than using container/heap, which boxes every pushed item into an interface.
type busItem struct {
	state busState
	cost  int32
}

type busQueue []busItem

func (q *busQueue) push(it busItem) {
	*q = append(*q, it)
	h := *q
	for i := len(h) - 1; i > 0; {
		parent := (i - 1) / 2
		if h[parent].cost <= h[i].cost {
			break
		}
		h[parent], h[i] = h[i], h[parent]
		i = parent
	}
}

func (q *busQueue) pop() busItem {
	h := *q
	top := h[0]
	last := len(h) - 1
	h[0] = h[last]
	*q = h[:last]
	h = *q
	for i := 0; ; {
		smallest := i
		for _, child := range [2]int{2*i + 1, 2*i + 2} {
			if child < len(h) && h[child].cost < h[smallest].cost {
				smallest = child
			}
		}
		if smallest == i {
			return top
		}
		h[i], h[smallest] = h[smallest], h[i]
		i = smallest
	}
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

	g := busGraphMemo.get(buildBusGraph)
	const unseen, noPrev = int32(-1), busState(-1)
	dist := make([]int32, len(g.stop))
	prev := make([]busState, len(g.stop))
	for i := range dist {
		dist[i], prev[i] = unseen, noPrev
	}

	pq := make(busQueue, 0, 256)
	for _, s := range g.at[origin.ID] {
		dist[s] = 0
		pq.push(busItem{s, 0})
	}

	goal := noPrev
	for len(pq) > 0 {
		it := pq.pop()
		if it.cost > dist[it.state] {
			continue
		}
		here := g.stop[it.state]
		if here == dest.ID {
			goal = it.state
			break
		}
		relax := func(next busState, cost int32) {
			if dist[next] == unseen || cost < dist[next] {
				dist[next] = cost
				prev[next] = it.state
				pq.push(busItem{next, cost})
			}
		}
		ri := g.route[it.state]
		if it.state+1 < g.first[ri]+g.count[ri] {
			relax(it.state+1, it.cost+1)
		}
		if it.state > g.first[ri] {
			relax(it.state-1, it.cost+1)
		}
		for _, other := range g.at[here] {
			if g.route[other] != ri {
				relax(other, it.cost+busTransferCost)
			}
		}
	}
	if goal == noPrev {
		return models.BusTrip{}, ErrBusUnreachable
	}

	var path []busState
	for s := goal; s != noPrev; s = prev[s] {
		path = append(path, s)
	}
	slices.Reverse(path)

	ref := func(s busState) models.BusStopRef {
		st, _ := store.BusStopByID(g.stop[s])
		return models.BusStopRef{ID: st.ID, Name: st.Name, Lat: st.Lat, Lon: st.Lon}
	}
	trip := models.BusTrip{
		From: models.BusStopRef{ID: origin.ID, Name: origin.Name, Lat: origin.Lat, Lon: origin.Lon},
		To:   models.BusStopRef{ID: dest.ID, Name: dest.Name, Lat: dest.Lat, Lon: dest.Lon},
		Legs: []models.BusTripLeg{},
	}
	var leg *models.BusTripLeg
	for _, s := range path {
		if routeID := g.ids[g.route[s]]; leg == nil || routeID != leg.RouteID {
			if leg != nil {
				trip.Legs = append(trip.Legs, *leg)
			}
			r, _ := store.BusRouteByID(routeID)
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
		trip.DistanceKm = round2(total)
	}
	return trip, nil
}
