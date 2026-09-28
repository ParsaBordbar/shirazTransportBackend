package services

import (
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

var lineStations keyedMemo[[]models.LineStation]

// LineStations returns the ordered stations of a line, each carrying the connections made at it.
// The result is shared and must be treated as read-only.
func LineStations(lineID string) []models.LineStation {
	return lineStations.get(lineID, computeLineStations)
}

func computeLineStations(lineID string) []models.LineStation {
	stations := store.StationsOnLine(lineID)
	if len(stations) == 0 {
		return nil
	}

	byStation := map[string][]models.LineConnection{}
	if line, ok := store.LineByID(lineID); ok {
		for _, c := range line.Connections {
			byStation[c.StationID] = append(byStation[c.StationID], c)
		}
	}

	out := make([]models.LineStation, 0, len(stations))
	for _, s := range stations {
		out = append(out, models.LineStation{
			RichStation: s,
			Connections: byStation[s.ID],
		})
	}
	return out
}
