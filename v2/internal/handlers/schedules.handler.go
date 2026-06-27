package handlers

import (
	"shirazMetro/internal/configs"
	"shirazMetro/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetMetroSchedule godoc
// @Summary      Get full schedule (legacy)
// @Description  Returns the full Line 1 schedule for all 4 combinations: weekday forward/backward and holiday forward/backward. Prefer GET /lines/line1/schedule.
// @Tags         Legacy
// @Produce      json
// @Success      200  {object}  models.MetroSchedules
// @Router       /schedules [get]
func GetMetroSchedule(c *fiber.Ctx) error {
	return c.JSON(configs.MetroSchedules)
}

// CalculateSchedule godoc
// @Summary      Compute timetable between two stations
// @Description  Returns every train departure from the origin (every 5 minutes between the first and last train) paired with its arrival at the destination, plus the total trip duration in minutes. Line 1 only. Direction (forward/backward) and weekday/holiday timetable are selected automatically.
// @Tags         Schedule
// @Produce      json
// @Param        origin   query  string  true   "Origin station ID (e.g. L1-01)"
// @Param        dest     query  string  true   "Destination station ID (e.g. L1-19)"
// @Param        holiday  query  bool    false  "Use the holiday timetable (default false)"
// @Success      200  {object}  models.ScheduleCalcResponse
// @Failure      400  {object}  map[string]string
// @Router       /schedules/calculate [get]
func CalculateSchedule(c *fiber.Ctx) error {
	origin := c.Query("origin")
	dest := c.Query("dest")
	if origin == "" || dest == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "origin and dest query parameters are required",
		})
	}

	// Accept "true"/"1"/"yes" as holiday.
	holiday := c.QueryBool("holiday", false) || c.Query("holiday") == "yes"

	resp, err := services.CalculateSchedule(origin, dest, holiday)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(resp)
}
