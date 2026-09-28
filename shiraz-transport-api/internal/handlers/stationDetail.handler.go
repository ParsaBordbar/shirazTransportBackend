package handlers

import (
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// GetStationByID godoc
// @Summary      Get a station by ID
// @Description  Returns full detail for a single station by its ID (e.g. "L1-01", "L2-09").
// @Tags         Stations
// @Produce      json
// @Param        stationId  path      string  true  "Station ID (e.g. L1-01)"
// @Success      200        {object}  models.RichStation
// @Failure      404        {object}  models.APIError
// @Router       /stations/{stationId} [get]
func GetStationByID(c *fiber.Ctx) error {
	stationID := c.Params("stationId")

	// O(1) index lookup — this used to scan both line slices linearly.
	if s, ok := store.StationByID(stationID); ok {
		return c.JSON(s)
	}
	return notFound(c, "station not found: "+stationID)
}

// GetAllStationsRich godoc
// @Summary      Get all stations
// @Description  Returns all rich stations across every line (Line 1 + Line 2), ordered by line then by station order. Optional filters narrow the list without changing the response shape.
// @Tags         Stations
// @Produce      json
// @Param        line         query  string  false  "Restrict to a line (line1, line2)"
// @Param        interchange  query  bool    false  "Only interchange stations"
// @Param        wheelchair   query  string  false  "Filter by wheelchair tag (yes, no, planned, limited)"
// @Success      200  {array}   models.RichStation
// @Failure      400  {object}  models.APIError
// @Router       /stations/all [get]
func GetAllStationsRich(c *fiber.Ctx) error {
	line := c.Query("line")
	if line != "" && !knownLine(line) {
		return badRequest(c, "unknown line: "+line)
	}
	wheelchair := c.Query("wheelchair")
	onlyInterchange := c.QueryBool("interchange", false)

	all := store.AllStations()
	if line == "" && wheelchair == "" && !onlyInterchange {
		return c.JSON(all)
	}

	// Build a new slice. The previous implementation did
	// append(configs.LineOneStations.StationsList, lineTwo...), which writes
	// into Line 1's backing array whenever it has spare capacity and can
	// corrupt the shared dataset.
	out := make([]models.RichStation, 0, len(all))
	for _, s := range all {
		if line != "" && s.LineID != line {
			continue
		}
		if onlyInterchange && !s.Interchange {
			continue
		}
		if wheelchair != "" && s.Wheelchair != wheelchair {
			continue
		}
		out = append(out, s)
	}
	return c.JSON(out)
}
