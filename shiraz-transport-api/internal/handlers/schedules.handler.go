package handlers

import (
	"fmt"
	"strings"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetMetroSchedule godoc
// @Summary      Get full schedule (legacy)
// @Description  Returns the first timetabled line's schedule for all 4 combinations: weekday forward/backward and holiday forward/backward. Prefer GET /lines/{lineId}/schedule, which serves every line.
// @Tags         Legacy
// @Produce      json
// @Success      200  {object}  models.MetroSchedules
// @Failure      404  {object}  models.APIError
// @Router       /schedules [get]
func GetMetroSchedule(c *fiber.Ctx) error {
	lines := configs.TimetabledLines()
	if len(lines) == 0 {
		return notFound(c, "no line publishes a timetable")
	}
	sched, _ := configs.ScheduleFor(lines[0])
	return c.JSON(sched)
}

// CalculateSchedule godoc
// @Summary      Compute timetable between two stations
// @Description  Returns every train departure from the origin (at the line's headway between the first and last train) paired with its arrival at the destination, plus the total trip duration in minutes. Both stations must be on the same line; a journey that changes lines is `/trip`'s job. On a day the line does not run (such as a public holiday, for a line with no holiday timetable) the schedule is empty and `note` says why.
// @Description
// @Description  Direction (forward/backward) is derived from the two stations, and the weekday/holiday timetable is resolved against the public-holiday calendar for the given date — pass `date=YYYY-MM-DD` to ask about another day. The resolved day comes back in `day`, including the occasion when there is one. `holiday=` still forces a timetable and is reported as `source: "override"`.
// @Tags         Schedule
// @Produce      json
// @Param        origin   query  string  true   "Origin station ID (e.g. L1-01)"
// @Param        dest     query  string  true   "Destination station ID (e.g. L1-19)"
// @Param        holiday  query  bool    false  "Force the holiday timetable; omit to resolve it from the calendar"
// @Param        date     query  string  false  "Service date as YYYY-MM-DD (default: today in the city's timezone)"
// @Success      200  {object}  models.ScheduleCalcResponse
// @Failure      400  {object}  models.APIError
// @Router       /schedules/calculate [get]
func CalculateSchedule(c *fiber.Ctx) error {
	origin := c.Query("origin")
	dest := c.Query("dest")
	if origin == "" || dest == "" {
		return badRequest(c, "origin and dest query parameters are required")
	}

	on, err := serviceDateParam(c)
	if err != nil {
		return badRequest(c, err.Error())
	}

	resp, err := services.CalculateScheduleOn(origin, dest, holidayOverride(c), on)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(resp)
}

// GetNextTrains godoc
// @Summary      Next departures from a station
// @Description  Returns the upcoming departures from a station in both directions, sorted by how soon they leave. Defaults to the current time in the city's timezone; pass at=HH:MM to query any other moment. An interchange is two station records, one per line, so ask for each to see both lines. On a day the line does not run (such as a public holiday, for a line with no holiday timetable) the list is empty and `note` says why.
// @Description
// @Description  Which timetable applies is resolved against the public-holiday calendar rather than asked of the caller; the resolved day, and the occasion when it is a holiday, come back in `day`.
// @Tags         Schedule
// @Produce      json
// @Param        station  query  string  true   "Station ID (e.g. L1-05)"
// @Param        at       query  string  false  "Reference time as HH:MM (default: now in the city's timezone)"
// @Param        holiday  query  bool    false  "Force the holiday timetable; omit to resolve it from the calendar"
// @Param        date     query  string  false  "Service date as YYYY-MM-DD (default: today in the city's timezone)"
// @Param        limit    query  int     false  "Departures per direction (default 5, max 50)"
// @Success      200  {object}  models.NextTrainsResponse
// @Failure      400  {object}  models.APIError
// @Router       /schedules/next [get]
func GetNextTrains(c *fiber.Ctx) error {
	station := c.Query("station")
	if station == "" {
		return badRequest(c, "the station query parameter is required")
	}

	on, err := serviceDateParam(c)
	if err != nil {
		return badRequest(c, err.Error())
	}

	resp, err := services.NextTrainsOn(station, c.Query("at"), holidayOverride(c), c.QueryInt("limit", 5), on)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(resp)
}

func holidayOverride(c *fiber.Ctx) *bool {
	raw, ok := c.Queries()["holiday"]
	if !ok {
		return nil
	}
	v := raw == "" || raw == "1" || strings.EqualFold(raw, "true") ||
		strings.EqualFold(raw, "yes") || strings.EqualFold(raw, "on")
	return &v
}

func serviceDateParam(c *fiber.Ctx) (time.Time, error) {
	loc := configs.City.Location()
	raw := c.Query("date")
	if raw == "" {
		return time.Now().In(loc), nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", raw)
	}
	return t.Add(12 * time.Hour), nil
}
