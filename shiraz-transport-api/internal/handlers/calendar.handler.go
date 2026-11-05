package handlers

import (
	"fmt"
	"strconv"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetCalendarMonth godoc
// @Summary      Render one Jalali month
// @Description  Returns a Jalali month ready to draw: every day with its Gregorian date, weekday, holiday flag and occasion, plus `leading_blanks` — how many empty cells precede the first day in a Saturday-first grid — so a calendar UI never has to do Jalali arithmetic of its own.
// @Description
// @Description  Defaults to the current month in the city's timezone. Holidays come from the cached public-holiday calendar; while that cache is cold every day comes back as an ordinary one.
// @Tags         Calendar
// @Produce      json
// @Param        year   query  int  false  "Jalali year (default: current)"
// @Param        month  query  int  false  "Jalali month 1-12 (default: current)"
// @Success      200  {object}  models.CalendarMonthView
// @Failure      400  {object}  models.APIError
// @Failure      404  {object}  models.APIError  "The city does not use the Jalali calendar"
// @Router       /calendar/month [get]
func GetCalendarMonth(c *fiber.Ctx) error {
	if !configs.City.UsesJalali() {
		return notFound(c, services.ErrNoJalaliCalendar.Error())
	}
	curYear, curMonth := services.CurrentJalaliMonth()

	year, err := intQuery(c, "year", curYear)
	if err != nil {
		return badRequest(c, err.Error())
	}
	month, err := intQuery(c, "month", curMonth)
	if err != nil {
		return badRequest(c, err.Error())
	}

	view, err := services.MonthView(year, month)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(view)
}

// GetCalendarYear godoc
// @Summary      Render a whole Jalali year
// @Description  Returns all twelve months of a Jalali year in the same shape as /calendar/month, for a UI that renders a year at a glance.
// @Tags         Calendar
// @Produce      json
// @Param        year  query  int  false  "Jalali year (default: current)"
// @Success      200  {array}   models.CalendarMonthView
// @Failure      400  {object}  models.APIError
// @Failure      404  {object}  models.APIError  "The city does not use the Jalali calendar"
// @Router       /calendar/year [get]
func GetCalendarYear(c *fiber.Ctx) error {
	if !configs.City.UsesJalali() {
		return notFound(c, services.ErrNoJalaliCalendar.Error())
	}
	curYear, _ := services.CurrentJalaliMonth()
	year, err := intQuery(c, "year", curYear)
	if err != nil {
		return badRequest(c, err.Error())
	}

	months := make([]*models.CalendarMonthView, 0, 12)
	for m := 1; m <= 12; m++ {
		view, err := services.MonthView(year, m)
		if err != nil {
			return badRequest(c, err.Error())
		}
		months = append(months, view)
	}
	return c.JSON(months)
}

// GetHolidays godoc
// @Summary      List public holidays
// @Description  Every official public holiday held in the cache, oldest first, with its Gregorian and Jalali date and the occasions it marks. Filter to one Jalali year with ?year=.
// @Tags         Calendar
// @Produce      json
// @Param        year  query  int  false  "Jalali year (default: every cached year)"
// @Success      200  {array}   models.Holiday
// @Failure      400  {object}  models.APIError
// @Router       /calendar/holidays [get]
func GetHolidays(c *fiber.Ctx) error {
	year, err := intQuery(c, "year", 0)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(services.Holidays(year))
}

// GetServiceDay godoc
// @Summary      Which timetable runs on a date
// @Description  Resolves a date to the timetable that applies: `weekday` or `holiday`, whether it is an official holiday and what it marks, and whether the network is closed. `source` distinguishes a calendar lookup from the assumed default served while the cache is cold.
// @Description
// @Description  Fridays are ordinary service days here — only the dates the public calendar marks switch the timetable.
// @Tags         Calendar
// @Produce      json
// @Param        date  query  string  false  "Date as YYYY-MM-DD (default: today in the city's timezone)"
// @Success      200  {object}  models.ServiceDay
// @Failure      400  {object}  models.APIError
// @Router       /calendar/service [get]
func GetServiceDay(c *fiber.Ctx) error {
	on, err := serviceDateParam(c)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(services.ServiceOn(on))
}

// GetToday godoc
// @Summary      Today at a glance
// @Description  What is happening right now: today's date in both calendars, which timetable is running and why, the network's first and last train for that timetable, whether trains are running at this moment, and the next public holiday.
// @Description
// @Description  `status` is one word a UI can render directly — `before_service`, `in_service`, `after_service` or `closed` — with `minutes_until_open` or `minutes_until_close` set only when that one applies, so a client never has to interpret a zero or a negative.
// @Tags         Calendar
// @Produce      json
// @Success      200  {object}  models.TodayStatus
// @Router       /calendar/today [get]
func GetToday(c *fiber.Ctx) error {
	return c.JSON(services.TodayStatus(time.Now().In(configs.City.Location())))
}

// GetCalendarStatus godoc
// @Summary      Holiday calendar cache status
// @Description  Cache metadata: whether a calendar source is configured, whether it has been fetched, which Jalali years are held, how many holidays, the age of the data and when it refreshes next.
// @Tags         Calendar
// @Produce      json
// @Success      200  {object}  models.CalendarStatus
// @Router       /calendar/status [get]
func GetCalendarStatus(c *fiber.Ctx) error {
	return c.JSON(services.CalendarCacheStatus())
}

func intQuery(c *fiber.Ctx, name string, def int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: expected a number", name, raw)
	}
	return v, nil
}
