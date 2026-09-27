package handlers

import (
	"shiraztransport/internal/configs"
	"shiraztransport/internal/services"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// GetLines godoc
// @Summary      List all lines
// @Description  Returns metadata for all metro lines, including service hours and headway. Lines under construction carry `status: under_construction` and null service hours.
// @Tags         Lines
// @Produce      json
// @Success      200  {array}   models.MetroLineInfo
// @Router       /lines [get]
func GetLines(c *fiber.Ctx) error {
	return c.JSON(configs.MetroLines.Lines)
}

// GetLineByID godoc
// @Summary      Get a line by ID
// @Description  Returns metadata for a single line: line1 and line2 are operational, line3 and line4 are under construction (`status`).
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {object}  models.MetroLineInfo
// @Failure      404     {object}  models.APIError
// @Router       /lines/{lineId} [get]
func GetLineByID(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	if line, ok := store.LineByID(lineID); ok {
		return c.JSON(line)
	}
	return notFound(c, "line not found: "+lineID)
}

// GetLineStations godoc
// @Summary      Get stations for a line
// @Description  Returns the ordered list of rich stations for the given line, including coordinates, landmarks, and interchange info. A station where this line meets another also carries a `connections` array naming the other line and the paired station on it, so a client rendering the line does not have to join this against /lines/:lineId to find the interchange.
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {array}   models.LineStation
// @Failure      404     {object}  models.APIError
// @Router       /lines/{lineId}/stations [get]
func GetLineStations(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	// Driven by the index rather than a hard-coded switch, so a third line only
	// needs a JSON file and a configs entry.
	if stations := services.LineStations(lineID); len(stations) > 0 {
		return c.JSON(stations)
	}
	return notFound(c, "no stations found for line: "+lineID)
}

// GetLineSchedule godoc
// @Summary      Get schedule for a line
// @Description  Returns the published timetable of a line: the first and last train from every station in each direction, and the headway (minutes between trains) the departures are spaced at. Line 1 runs every 5 minutes with a reduced holiday timetable; Line 2 runs every 40 minutes and its holiday tables are empty because the line does not operate on public holidays.
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {object}  models.MetroSchedules
// @Failure      404     {object}  models.APIError
// @Router       /lines/{lineId}/schedule [get]
func GetLineSchedule(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	if sched, ok := configs.ScheduleFor(lineID); ok {
		return c.JSON(sched)
	}
	return notFound(c, "no schedule available for line: "+lineID)
}
