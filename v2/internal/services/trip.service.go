package services

import (
	"fmt"
	"shirazMetro/internal/configs"
	"shirazMetro/internal/models"
)

// allStations returns every station across all lines.
func allStations() []models.RichStation {
	all := make([]models.RichStation, 0, len(configs.LineOneStations.StationsList)+len(configs.LineTwoStations.StationsList))
	all = append(all, configs.LineOneStations.StationsList...)
	all = append(all, configs.LineTwoStations.StationsList...)
	return all
}

func stationByID(id string) (models.RichStation, bool) {
	for _, s := range allStations() {
		if s.ID == id {
			return s, true
		}
	}
	return models.RichStation{}, false
}

// interchangePartner returns the station ID on the other line at an interchange.
// Both sides of every interchange must declare each other in interchange_with.
func interchangePartner(s models.RichStation) (string, bool) {
	if !s.Interchange || len(s.InterchangeWith) == 0 {
		return "", false
	}
	targetLine := s.InterchangeWith[0]
	// Find the station on targetLine that points back to s.LineID
	for _, other := range allStations() {
		if other.LineID != targetLine || !other.Interchange {
			continue
		}
		for _, iw := range other.InterchangeWith {
			if iw == s.LineID {
				return other.ID, true
			}
		}
	}
	return "", false
}

// stationsOnLine returns all stations for a given lineID ordered by Order.
func stationsOnLine(lineID string) []models.RichStation {
	var list []models.RichStation
	switch lineID {
	case "line1":
		list = configs.LineOneStations.StationsList
	case "line2":
		list = configs.LineTwoStations.StationsList
	}
	return list
}

// PlanTrip finds the shortest path between two station IDs using BFS over the
// physical station graph (adjacency along each line + interchange edges).
func PlanTrip(originID, destID string) (*models.TripPlan, error) {
	origin, ok := stationByID(originID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", originID)
	}
	dest, ok := stationByID(destID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", destID)
	}
	if originID == destID {
		return nil, fmt.Errorf("origin and destination are the same station")
	}

	type node struct {
		id   string
		prev *node
		edge string // "ride" or "transfer"
	}

	visited := map[string]bool{}
	queue := []*node{{id: originID}}
	visited[originID] = true

	// Build adjacency: for each station, its neighbours are the prev/next on the
	// same line and its interchange partner (if any).
	neighbours := func(id string) []string {
		s, ok := stationByID(id)
		if !ok {
			return nil
		}
		var result []string
		line := stationsOnLine(s.LineID)
		for _, ls := range line {
			if ls.Order == s.Order-1 || ls.Order == s.Order+1 {
				result = append(result, ls.ID)
			}
		}
		// Interchange edge: both sides now declare each other in the JSON
		if partner, ok := interchangePartner(s); ok {
			result = append(result, partner)
		}
		return result
	}

	var found *node
	for len(queue) > 0 && found == nil {
		cur := queue[0]
		queue = queue[1:]
		for _, nb := range neighbours(cur.id) {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			n := &node{id: nb, prev: cur}
			if nb == destID {
				found = n
				break
			}
			queue = append(queue, n)
		}
	}

	if found == nil {
		return nil, fmt.Errorf("no route found between %s and %s", originID, destID)
	}

	// Reconstruct path (reversed)
	path := []string{}
	for n := found; n != nil; n = n.prev {
		path = append([]string{n.id}, path...)
	}

	// Build steps — group consecutive stations on the same line into one step.
	plan := &models.TripPlan{
		Origin:      originID,
		Destination: destID,
	}

	i := 0
	for i < len(path)-1 {
		segStart := path[i]
		segStartStation, _ := stationByID(segStart)
		j := i + 1
		for j < len(path) {
			cur, _ := stationByID(path[j])
			if cur.LineID != segStartStation.LineID {
				break
			}
			j++
		}
		segEnd := path[j-1]
		segEndStation, _ := stationByID(segEnd)

		stops := j - 1 - i
		plan.TotalStops += stops

		// Determine direction label (toward terminal in that direction)
		direction := directionLabel(segStartStation, segEndStation)

		step := models.TripStep{
			Line:      segStartStation.LineID,
			From:      segStart,
			FromName:  segStartStation.NameEn,
			To:        segEnd,
			ToName:    segEndStation.NameEn,
			Stops:     stops,
			Direction: direction,
		}
		plan.Steps = append(plan.Steps, step)

		if j < len(path) {
			plan.Transfers++
		}
		// Advance to the boarding station of the next line. path[j-1] and path[j]
		// are the two sides of an interchange (same physical station, different
		// line), so the next ride starts at path[j]. Using j-1 here would re-process
		// the same index whenever a transfer segment is a single hop, spinning the
		// loop forever.
		i = j
	}

	_ = origin
	_ = dest
	return plan, nil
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
