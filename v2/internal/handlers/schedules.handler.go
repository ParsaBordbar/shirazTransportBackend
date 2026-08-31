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
// @Failure      400  {object}  models.APIError
// @Router       /schedules/calculate [get]
func CalculateSchedule(c *fiber.Ctx) error {
	origin := c.Query("origin")
	dest := c.Query("dest")
	if origin == "" || dest == "" {
		return badRequest(c, "origin and dest query parameters are required")
	}

	resp, err := services.CalculateSchedule(origin, dest, holidayParam(c))
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(resp)
}

// GetNextTrains godoc
// @Summary      Next departures from a station
// @Description  Returns the upcoming departures from a station in both directions, sorted by how soon they leave. Defaults to the current time in Asia/Tehran; pass at=HH:MM to query any other moment. Line 1 only, since that is the only line with timetable data.
// @Tags         Schedule
// @Produce      json
// @Param        station  query  string  true   "Station ID (e.g. L1-05)"
// @Param        at       query  string  false  "Reference time as HH:MM (default: now in Asia/Tehran)"
// @Param        holiday  query  bool    false  "Use the holiday timetable (default false)"
// @Param        limit    query  int     false  "Departures per direction (default 5, max 50)"
// @Success      200  {object}  models.NextTrainsResponse
// @Failure      400  {object}  models.APIError
// @Router       /schedules/next [get]
func GetNextTrains(c *fiber.Ctx) error {
	station := c.Query("station")
	if station == "" {
		return badRequest(c, "the station query parameter is required")
	}

	resp, err := services.NextTrains(station, c.Query("at"), holidayParam(c), c.QueryInt("limit", 5))
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(resp)
}

// holidayParam accepts true/1/yes for the holiday flag.
func holidayParam(c *fiber.Ctx) bool {
	return c.QueryBool("holiday", false) || c.Query("holiday") == "yes"
}
