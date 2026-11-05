package services

import (
	"container/heap"
	"fmt"
	"math"
	"slices"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// stationByID is an O(1) index lookup.
func stationByID(id string) (models.RichStation, bool) { return store.StationByID(id) }

// openStation resolves a station ID and refuses one that is not in service yet.
func openStation(id string) (models.RichStation, error) {
	s, ok := stationByID(id)
	if !ok {
		return s, fmt.Errorf("station not found: %s", id)
	}
	if s.Status != store.StatusOperational {
		return s, fmt.Errorf("station %s (%s) is not open yet: %s", id, s.NameEn, s.Status)
	}
	return s, nil
}

// stationsOnLine returns all stations for a given lineID ordered by Order.
func stationsOnLine(lineID string) []models.RichStation { return store.StationsOnLine(lineID) }

// --- Dijkstra over the precomputed weighted graph ---------------------------

type pqItem struct {
	id      string
	minutes int
	index   int
}

type priorityQueue []*pqItem

func (pq priorityQueue) Len() int           { return len(pq) }
func (pq priorityQueue) Less(i, j int) bool { return pq[i].minutes < pq[j].minutes }
func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}
func (pq *priorityQueue) Push(x any) { it := x.(*pqItem); it.index = len(*pq); *pq = append(*pq, it) }
func (pq *priorityQueue) Pop() any {
	old := *pq
	n := len(old)
	it := old[n-1]
	*pq = old[:n-1]
	return it
}

// shortestPath returns the minute-optimal station sequence between two IDs.
// The old implementation was an unweighted BFS that rebuilt the whole station
// slice on every neighbour lookup; this walks the graph built once at startup
// and minimises travel time rather than raw hop count.
//
// allow rejects edges the route may not use. Filtering inside the search rather
// than checking the finished path is what makes an accessible route possible at
// all: a route that changes lines at a different interchange is still a valid
// answer, and only the search can find it.
//
// A transfer out of the origin or into the destination costs nothing. Both sides
// of an interchange are one physical station, so a rider who starts or ends there
// does not change trains; charging for it would also skew which route wins.
func shortestPath(originID, destID string, allow func(from string, e store.Edge) bool) ([]string, int, error) {
	dist := map[string]int{originID: 0}
	prev := map[string]string{}
	done := map[string]bool{}

	pq := &priorityQueue{}
	heap.Init(pq)
	heap.Push(pq, &pqItem{id: originID, minutes: 0})

	for pq.Len() > 0 {
		cur := heap.Pop(pq).(*pqItem)
		if done[cur.id] {
			continue
		}
		done[cur.id] = true
		if cur.id == destID {
			break
		}

		for _, e := range store.Neighbors(cur.id) {
			if done[e.To] || !allow(cur.id, e) {
				continue
			}
			cost := e.Minutes
			if e.Kind == store.EdgeTransfer && (cur.id == originID || e.To == destID) {
				cost = 0
			}
			alt := cur.minutes + cost
			if best, seen := dist[e.To]; !seen || alt < best {
				dist[e.To] = alt
				prev[e.To] = cur.id
				heap.Push(pq, &pqItem{id: e.To, minutes: alt})
			}
		}
	}

	if _, ok := dist[destID]; !ok {
		return nil, 0, fmt.Errorf("no route found between %s and %s", originID, destID)
	}

	path := []string{destID}
	for at := destID; at != originID; {
		p, ok := prev[at]
		if !ok {
			return nil, 0, fmt.Errorf("no route found between %s and %s", originID, destID)
		}
		path = append([]string{p}, path...)
		at = p
	}
	return path, dist[destID], nil
}

// PlanTrip finds the fastest route between two station IDs and returns it
// broken into per-line steps, enriched with duration, distance, the full
// station sequence and the cheapest covering fare.
// tripPlans caches finished plans. Dijkstra over an immutable graph is
// deterministic, so the same pair always yields the same plan, and /trip is the
// most expensive endpoint in the API.
//
// The key is only ever formed from two IDs that have already been resolved
// against the store, which bounds the cache at stations², a few hundred
// entries. Caching before that check would let a caller mint an unbounded
// number of keys from the query string and turn this into a memory leak.
var tripPlans keyedMemo[*models.TripPlan]

// TripOptions are the routing constraints a caller can impose. They are part of
// the cache key, so every field here must have a small, closed range of values.
type TripOptions struct {
	// Wheelchair restricts the route to step-free stations. It changes which
	// path is optimal, not just how the result is labelled, so it is a routing
	// input rather than a filter applied afterwards.
	Wheelchair bool
}

func (o TripOptions) cacheKey() string {
	if o.Wheelchair {
		return "wc"
	}
	return "-"
}

// stepFree reports whether a station is usable by a wheelchair rider.
// "planned" means the lift is not built yet, so it counts as not accessible —
// sending someone to a station that has no lift yet would be worse than telling
// them there is no step-free route.
func stepFree(id string) bool {
	s, ok := stationByID(id)
	return ok && s.Wheelchair == "yes"
}

// anyEdge is the unconstrained routing filter.
func anyEdge(string, store.Edge) bool { return true }

// stepFreeEdge blocks only the moves a wheelchair rider physically cannot make.
//
// It deliberately does not reject riding *through* an inaccessible station: the
// rider stays on the train and never touches the platform, so a step-only stop
// mid-route is irrelevant. What matters is where they get on, change and get
// off — boarding and alighting are checked before the search, and changing
// lines is this edge.
func stepFreeEdge(from string, e store.Edge) bool {
	if e.Kind != store.EdgeTransfer {
		return true
	}
	return stepFree(from) && stepFree(e.To)
}

// PlanTrip finds the fastest route between two station IDs and returns it
// broken into per-line steps, enriched with duration, distance, the full
// station sequence and the cheapest covering fare. The returned plan is shared
// and must be treated as read-only.
func PlanTrip(originID, destID string) (*models.TripPlan, error) {
	return PlanTripWith(originID, destID, TripOptions{})
}

// PlanTripWith is PlanTrip under routing constraints. The returned plan is
// shared and must be treated as read-only.
func PlanTripWith(originID, destID string, opts TripOptions) (*models.TripPlan, error) {
	origin, err := openStation(originID)
	if err != nil {
		return nil, err
	}
	dest, err := openStation(destID)
	if err != nil {
		return nil, err
	}
	if sameStation(originID, destID) {
		return nil, fmt.Errorf("origin and destination are the same station")
	}

	// Reject an impossible request with the reason, before the search runs and
	// reports the useless "no route found" instead.
	if opts.Wheelchair {
		if !stepFree(originID) {
			return nil, fmt.Errorf("origin %s (%s) is not step-free: wheelchair access is %q", originID, origin.NameEn, origin.Wheelchair)
		}
		if !stepFree(destID) {
			return nil, fmt.Errorf("destination %s (%s) is not step-free: wheelchair access is %q", destID, dest.NameEn, dest.Wheelchair)
		}
	}

	// Both IDs are known station IDs by this point and the option set has a
	// closed range, so the key space stays bounded at stations² × options.
	key := originID + "\x00" + destID + "\x00" + opts.cacheKey()
	plan := tripPlans.get(key, func(string) *models.TripPlan {
		p, err := computeTripPlan(originID, destID, opts)
		if err != nil {
			return nil
		}
		return p
	})
	if plan == nil {
		if opts.Wheelchair {
			return nil, fmt.Errorf("no step-free route found between %s and %s", originID, destID)
		}
		return nil, fmt.Errorf("no route found between %s and %s", originID, destID)
	}
	return plan, nil
}

// sameStation reports whether two records are one place to a rider: the same
// ID, or the two sides of an interchange.
func sameStation(a, b string) bool {
	return a == b || slices.Contains(store.PartnersOf(a), b)
}

// trimInterchangeEnds drops a transfer edge from either end of a path. The search
// charges nothing for those (see shortestPath), and no train is involved, so they
// must not surface as a change of line, or as a zero-stop ride on a line the rider
// never boards.
func trimInterchangeEnds(path []string) []string {
	onSameLine := func(a, b string) bool {
		sa, _ := stationByID(a)
		sb, _ := stationByID(b)
		return sa.LineID == sb.LineID
	}
	if len(path) > 2 && !onSameLine(path[0], path[1]) {
		path = path[1:]
	}
	if n := len(path); n > 2 && !onSameLine(path[n-2], path[n-1]) {
		path = path[:n-1]
	}
	return path
}

func computeTripPlan(originID, destID string, opts TripOptions) (*models.TripPlan, error) {
	origin, _ := stationByID(originID)
	dest, _ := stationByID(destID)

	allow := anyEdge
	if opts.Wheelchair {
		allow = stepFreeEdge
	}

	path, totalMinutes, err := shortestPath(originID, destID, allow)
	if err != nil {
		return nil, err
	}
	path = trimInterchangeEnds(path)

	plan := &models.TripPlan{
		Origin:          originID,
		Destination:     destID,
		OriginName:      origin.NameEn,
		DestinationName: dest.NameEn,
		TotalMinutes:    totalMinutes,
		Path:            path,
		Accessible:      true,
	}

	linesSeen := map[string]bool{}

	// Group consecutive stations on the same line into one ride step.
	i := 0
	for i < len(path)-1 {
		segStartStation, _ := stationByID(path[i])
		j := i + 1
		for j < len(path) {
			cur, _ := stationByID(path[j])
			if cur.LineID != segStartStation.LineID {
				break
			}
			j++
		}
		segEndStation, _ := stationByID(path[j-1])

		stops := j - 1 - i
		if stops == 0 {
			// Changed onto this line only to change again: nothing was ridden.
			if j < len(path) {
				plan.Transfers++
			}
			i = j
			continue
		}
		plan.TotalStops += stops

		startIdx, _ := store.IndexOnLine(segStartStation.ID)
		endIdx, _ := store.IndexOnLine(segEndStation.ID)
		minutes := store.TravelMinutes(segStartStation.LineID, startIdx, endIdx)
		plan.RideMinutes += minutes

		segIDs := append([]string(nil), path[i:j]...)
		segKm := pathDistanceKm(segIDs)
		plan.DistanceKm += segKm

		step := models.TripStep{
			Line:       segStartStation.LineID,
			From:       segStartStation.ID,
			FromName:   segStartStation.NameEn,
			To:         segEndStation.ID,
			ToName:     segEndStation.NameEn,
			Stops:      stops,
			Direction:  directionLabel(segStartStation, segEndStation),
			FromNameFa: segStartStation.Name,
			ToNameFa:   segEndStation.Name,
			Kind:       store.EdgeRide,
			Minutes:    minutes,
			StationIDs: segIDs,
			DistanceKm: round2(segKm),
		}
		if line, ok := store.LineByID(segStartStation.LineID); ok {
			step.LineName = line.NameEn
			step.LineColor = line.Color
		}
		plan.Steps = append(plan.Steps, step)

		if !linesSeen[segStartStation.LineID] {
			linesSeen[segStartStation.LineID] = true
			plan.LinesUsed = append(plan.LinesUsed, segStartStation.LineID)
		}

		if j < len(path) {
			plan.Transfers++
		}
		// path[j-1] and path[j] are the two sides of one interchange (same
		// physical station, different line), so the next ride starts at path[j].
		// Using j-1 would re-process the same index whenever a segment is a
		// single hop, spinning the loop forever.
		i = j
	}

	plan.TransferMinutes = plan.Transfers * store.TransferMinutes
	plan.DistanceKm = round2(plan.DistanceKm)

	// Step-free means the stations the rider actually uses — board, change,
	// alight — are step-free. A station the train merely passes through is not
	// part of that, which is the same rule stepFreeEdge routes by.
	for _, id := range append(usedStations(plan), originID, destID) {
		if !stepFree(id) {
			plan.Accessible = false
			break
		}
	}

	plan.Fare = cheapestFareFor(plan.LinesUsed, plan.Transfers)

	return plan, nil
}

// usedStations lists the stations a rider sets foot in: the ends of every ride
// step, which covers boarding, alighting and both sides of each interchange.
func usedStations(plan *models.TripPlan) []string {
	ids := make([]string, 0, len(plan.Steps)*2)
	for _, step := range plan.Steps {
		ids = append(ids, step.From, step.To)
	}
	return ids
}

// pathDistanceKm sums the great-circle distance along a station sequence.
func pathDistanceKm(ids []string) float64 {
	total := 0.0
	for k := 1; k < len(ids); k++ {
		a, okA := stationByID(ids[k-1])
		b, okB := stationByID(ids[k])
		if !okA || !okB {
			continue
		}
		total += utils.HaversineMeters(a.Lat, a.Lon, b.Lat, b.Lon) / 1000
	}
	return total
}

// cheapestFareFor picks the lowest-priced single-journey product that is valid
// on every line the trip uses. Multi-trip products (10-trip cards, monthly
// passes) and concession fares are excluded — they are not a per-journey price
// available to every rider.
func cheapestFareFor(linesUsed []string, transfers int) *models.TripFare {
	var best *models.Fare
	for i := range configs.MetroFares.Fares {
		f := configs.MetroFares.Fares[i]
		if !isSingleJourneyFare(f) {
			continue
		}
		if !coversAll(f.ValidForLines, linesUsed) {
			continue
		}
		if transfers > 0 && !f.TransferAllowed {
			continue
		}
		if best == nil || f.PriceIRR < best.PriceIRR {
			b := f
			best = &b
		}
	}
	if best == nil {
		return &models.TripFare{
			Note: "no single-journey fare currently covers this trip — see /fares for multi-trip and pass products",
		}
	}
	return &models.TripFare{
		ID:         best.ID,
		NameEn:     best.NameEn,
		Name:       best.Name,
		PriceIRR:   best.PriceIRR,
		PriceToman: best.PriceToman,
	}
}

// isSingleJourneyFare reports whether a product prices exactly one journey and
// is available to every rider. Multi-trip cards, period passes and concession
// fares all price something else, so quoting one as the cost of this trip would
// be wrong by a factor of ten or more.
func isSingleJourneyFare(f models.Fare) bool {
	return f.Trips == nil && f.Period == "" && !f.RequiresID
}

func coversAll(validFor, needed []string) bool {
	for _, n := range needed {
		found := false
		for _, v := range validFor {
			if v == n || v == "all" {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// directionLabel returns the terminal station name in the direction of travel.
func directionLabel(from, to models.RichStation) string {
	line := stationsOnLine(from.LineID)
	if len(line) == 0 {
		return ""
	}
	if to.Order > from.Order {
		return "toward " + line[len(line)-1].NameEn
	}
	return "toward " + line[0].NameEn
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
