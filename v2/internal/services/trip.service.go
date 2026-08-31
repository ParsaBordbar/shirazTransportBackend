package services

import (
	"container/heap"
	"fmt"
	"math"

	"shirazMetro/internal/configs"
	"shirazMetro/internal/models"
	"shirazMetro/internal/store"
	"shirazMetro/internal/utils"
)

// stationByID is an O(1) index lookup.
func stationByID(id string) (models.RichStation, bool) { return store.StationByID(id) }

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
func shortestPath(originID, destID string) ([]string, int, error) {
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
			if done[e.To] {
				continue
			}
			alt := cur.minutes + e.Minutes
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

// PlanTrip finds the fastest route between two station IDs and returns it
// broken into per-line steps, enriched with duration, distance, the full
// station sequence and the cheapest covering fare. The returned plan is shared
// and must be treated as read-only.
func PlanTrip(originID, destID string) (*models.TripPlan, error) {
	if _, ok := stationByID(originID); !ok {
		return nil, fmt.Errorf("station not found: %s", originID)
	}
	if _, ok := stationByID(destID); !ok {
		return nil, fmt.Errorf("station not found: %s", destID)
	}
	if originID == destID {
		return nil, fmt.Errorf("origin and destination are the same station")
	}

	// Both IDs are known station IDs by this point, so the key space is closed.
	plan := tripPlans.get(originID+"\x00"+destID, func(string) *models.TripPlan {
		p, err := computeTripPlan(originID, destID)
		if err != nil {
			return nil
		}
		return p
	})
	if plan == nil {
		return nil, fmt.Errorf("no route found between %s and %s", originID, destID)
	}
	return plan, nil
}

func computeTripPlan(originID, destID string) (*models.TripPlan, error) {
	origin, _ := stationByID(originID)
	dest, _ := stationByID(destID)

	path, totalMinutes, err := shortestPath(originID, destID)
	if err != nil {
		return nil, err
	}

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

	for _, id := range path {
		if s, ok := stationByID(id); ok && s.Wheelchair != "yes" {
			plan.Accessible = false
			break
		}
	}

	plan.Fare = cheapestFareFor(plan.LinesUsed, plan.Transfers)

	return plan, nil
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
		if f.Trips != nil || f.RequiresID {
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
