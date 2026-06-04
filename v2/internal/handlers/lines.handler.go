package handlers

import (
	"shirazMetro/internal/configs"

	"github.com/gofiber/fiber/v2"
)

// GetLines godoc
// @Summary      List all lines
// @Description  Returns metadata for all metro lines (both operational and under construction).
// @Tags         Lines
// @Produce      json
// @Success      200  {array}   models.MetroLineInfo
// @Router       /lines [get]
func GetLines(c *fiber.Ctx) error {
	return c.JSON(configs.MetroLines.Lines)
}

// GetLineByID godoc
// @Summary      Get a line by ID
// @Description  Returns metadata for a single line. Use "line1" or "line2" as the ID.
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {object}  models.MetroLineInfo
// @Failure      404     {object}  map[string]string
// @Router       /lines/{lineId} [get]
func GetLineByID(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	for _, line := range configs.MetroLines.Lines {
		if line.ID == lineID {
			return c.JSON(line)
		}
	}

	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
		"error": "line not found: " + lineID,
	})
}

// GetLineStations godoc
// @Summary      Get stations for a line
// @Description  Returns the ordered list of rich stations for the given line, including coordinates, landmarks, and interchange info.
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {array}   models.RichStation
// @Failure      404     {object}  map[string]string
// @Router       /lines/{lineId}/stations [get]
func GetLineStations(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	switch lineID {
	case "line1":
		return c.JSON(configs.LineOneStations.StationsList)
	case "line2":
		return c.JSON(configs.LineTwoStations.StationsList)
	default:
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "no stations found for line: " + lineID,
		})
	}
}

// GetLineSchedule godoc
// @Summary      Get schedule for a line
// @Description  Returns the full schedule (weekday/holiday, forward/backward) for the given line. Currently only Line 1 has schedule data.
// @Tags         Lines
// @Produce      json
// @Param        lineId  path      string  true  "Line ID (e.g. line1)"
// @Success      200     {object}  models.MetroSchedules
// @Failure      404     {object}  map[string]string
// @Router       /lines/{lineId}/schedule [get]
func GetLineSchedule(c *fiber.Ctx) error {
	lineID := c.Params("lineId")

	switch lineID {
	case "line1":
		return c.JSON(configs.MetroSchedules)
	default:
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "no schedule available for line: " + lineID,
		})
	}
}
