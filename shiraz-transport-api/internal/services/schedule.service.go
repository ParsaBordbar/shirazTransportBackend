package services

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

const clockLayout = "15:04"

// Timetables are per line, keyed by station name, and expanded into departures
// every headway_minutes between a station's first and last train. Line 1 runs a
// 5-minute headway seven days a week with a reduced holiday table; Line 2 runs
// every 40 minutes and publishes no holiday table at all, because it does not
// run on public holidays. Every consumer of a timetable — the calculator, next
// trains, the time-aware trip planner, the GTFS feed and the calendar's
// service-day answer — goes through lineTimetable so they cannot disagree.

// Reasons a timetable lookup can come back empty.
var (
	// errNoTimetable: the line publishes no timetable at all.
	errNoTimetable = errors.New("no published timetable for this line")
	// errLineClosed: the line publishes a timetable, but not for this service day.
	errLineClosed = errors.New("line does not run on this service day")
)

// lineTimetable returns one direction of a line's timetable for a service day,
// with the headway its departures are spaced at.
func lineTimetable(lineID string, forward, holiday bool) (map[string]models.TimeRange, int, error) {
	sched, ok := configs.ScheduleFor(lineID)
	if !ok || (!sched.ServiceFor(false) && !sched.ServiceFor(true)) {
		return nil, 0, errNoTimetable
	}
	if !sched.ServiceFor(holiday) {
		return nil, 0, errLineClosed
	}
	return sched.Direction(forward, holiday), sched.HeadwayMinutes, nil
}

// closedNote is the human-readable reason a line-specific answer is empty.
func closedNote(lineID string, holiday bool) string {
	name := lineID
	if l, ok := store.LineByID(lineID); ok {
		name = l.NameEn
	}
	return name + " does not run on " + serviceLabel(holiday) + "s"
}

// CalculateSchedule computes the per-train timetable between two stations on
// the same line, identified by their IDs (e.g. "L1-01"). It picks the
// directional (forward/backward, weekday/holiday) timetable, generates
// departures from the origin at the line's headway between its first and last
// train, then offsets each by the trip duration to get the arrival at the
// destination.
//
// Both stations must be on one line; a journey that changes lines is /trip's job.
func CalculateSchedule(originID, destID string, holiday bool) (*models.ScheduleCalcResponse, error) {
	return CalculateScheduleOn(originID, destID, &holiday, time.Now().In(Tehran()))
}

// CalculateScheduleOn is CalculateSchedule with the service day resolved from the calendar
// when holiday is nil.
func CalculateScheduleOn(originID, destID string, holiday *bool, on time.Time) (*models.ScheduleCalcResponse, error) {
	day := resolveServiceDay(on, holiday)
	resp, err := calculateSchedule(originID, destID, day.Holiday)
	if err != nil {
		return nil, err
	}
	resp.Day = &day
	return resp, nil
}

func calculateSchedule(originID, destID string, holiday bool) (*models.ScheduleCalcResponse, error) {
	origin, ok := stationByID(originID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", originID)
	}
	dest, ok := stationByID(destID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", destID)
	}
	if origin.LineID != dest.LineID {
		return nil, fmt.Errorf("origin and destination must be on the same line; use /trip for a journey that changes lines")
	}
	if originID == destID {
		return nil, fmt.Errorf("origin and destination are the same station")
	}

	// Station order is 1-based; segment costs are indexed 0-based.
	startIdx := origin.Order - 1
	destIdx := dest.Order - 1
	isForward := startIdx < destIdx

	// store.TravelMinutes is the single source of truth for ride durations —
	// the trip planner charges the same per-segment costs.
	tripDuration := store.TravelMinutes(origin.LineID, startIdx, destIdx)

	resp := &models.ScheduleCalcResponse{
		StartStation:       origin.Name,
		DestinationStation: dest.Name,
		Schedule:           []models.ScheduleEntry{},
		TripDuration:       tripDuration,
	}

	table, headway, err := lineTimetable(origin.LineID, isForward, holiday)
	switch {
	case errors.Is(err, errLineClosed):
		// An empty timetable is the answer, not an error: the line exists and
		// the stations are real, there is simply no train today.
		resp.Note = closedNote(origin.LineID, holiday)
		return resp, nil
	case err != nil:
		return nil, err
	}
	resp.HeadwayMinutes = headway

	tr, ok := table[origin.Name]
	if !ok {
		return nil, fmt.Errorf("no schedule data for station %q", origin.Name)
	}

	departures, err := generateTimes(tr.Start, tr.End, headway)
	if err != nil {
		return nil, err
	}
	resp.Schedule = addTripTime(departures, tripDuration)
	return resp, nil
}

// NextTrains returns the upcoming departures from a station in both directions,
// starting at the given wall-clock time. limit caps the departures per
// direction.
func NextTrains(stationID, at string, holiday bool, limit int) (*models.NextTrainsResponse, error) {
	return NextTrainsOn(stationID, at, &holiday, limit, time.Now().In(Tehran()))
}

// NextTrainsOn is NextTrains with the service day resolved from the calendar when holiday is nil.
func NextTrainsOn(stationID, at string, holiday *bool, limit int, on time.Time) (*models.NextTrainsResponse, error) {
	day := resolveServiceDay(on, holiday)
	resp, err := nextTrains(stationID, at, day.Holiday, limit)
	if err != nil {
		return nil, err
	}
	resp.Day = &day
	if day.Closed {
		resp.Departures = nil
	}
	return resp, nil
}

// resolveServiceDay is the calendar's answer for a date, unless holiday forces one.
func resolveServiceDay(on time.Time, holiday *bool) models.ServiceDay {
	day := ServiceOn(on)
	if holiday != nil {
		day = overrideService(day, *holiday)
	}
	return day
}

func overrideService(day models.ServiceDay, holiday bool) models.ServiceDay {
	if day.Holiday == holiday {
		return day
	}
	day.Holiday = holiday
	day.Service = serviceLabel(holiday)
	day.Source = "override"
	if !holiday {
		day.Occasions = nil
	}
	day.ClosedLines = closedLinesFor(holiday)
	day.Closed = !timetableExistsFor(holiday)
	return day
}

func nextTrains(stationID, at string, holiday bool, limit int) (*models.NextTrainsResponse, error) {
	s, ok := stationByID(stationID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", stationID)
	}
	if limit <= 0 || limit > 50 {
		limit = 5
	}

	now, err := parseClock(at)
	if err != nil {
		return nil, err
	}

	line := store.StationsOnLine(s.LineID)
	idx, _ := store.IndexOnLine(s.ID)

	resp := &models.NextTrainsResponse{
		StationID:   s.ID,
		StationName: s.NameEn,
		At:          now.Format(clockLayout),
		Holiday:     holiday,
		Service:     serviceLabel(holiday),
	}

	// Forward = toward the last station on the line, backward = toward the first.
	directions := []struct {
		forward bool
		toward  models.RichStation
	}{
		{true, line[len(line)-1]},
		{false, line[0]},
	}

	for _, d := range directions {
		// A terminus has no departures in the direction it already faces.
		if d.forward && idx == len(line)-1 {
			continue
		}
		if !d.forward && idx == 0 {
			continue
		}

		table, headway, err := lineTimetable(s.LineID, d.forward, holiday)
		switch {
		case errors.Is(err, errLineClosed):
			resp.Note = closedNote(s.LineID, holiday)
			continue
		case err != nil:
			return nil, err
		}
		tr, ok := table[s.Name]
		if !ok {
			continue
		}
		times, err := generateTimes(tr.Start, tr.End, headway)
		if err != nil {
			return nil, err
		}

		added := 0
		for _, t := range times {
			dep, err := time.Parse(clockLayout, t)
			if err != nil || dep.Before(now) {
				continue
			}
			resp.Departures = append(resp.Departures, models.NextTrain{
				Departure:   t,
				Direction:   "toward " + d.toward.NameEn,
				TowardID:    d.toward.ID,
				TowardName:  d.toward.NameEn,
				MinutesAway: int(dep.Sub(now).Minutes()),
			})
			added++
			if added >= limit {
				break
			}
		}
	}

	sort.SliceStable(resp.Departures, func(i, j int) bool {
		return resp.Departures[i].MinutesAway < resp.Departures[j].MinutesAway
	})

	return resp, nil
}

func serviceLabel(holiday bool) string {
	if holiday {
		return "holiday"
	}
	return "weekday"
}

// parseClock accepts "HH:MM"; an empty string means "now in Asia/Tehran".
func parseClock(at string) (time.Time, error) {
	if at == "" {
		loc, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			// Zoneinfo may be absent in a scratch container; fall back to a
			// fixed +03:30 offset rather than silently reporting UTC times.
			loc = time.FixedZone("IRST", 3*3600+1800)
		}
		n := time.Now().In(loc)
		at = n.Format(clockLayout)
	}
	t, err := time.Parse(clockLayout, at)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time %q: expected HH:MM", at)
	}
	return t, nil
}

// generateTimes returns "HH:MM" stamps from start to end (inclusive) every
// intervalMinutes.
func generateTimes(start, end string, intervalMinutes int) ([]string, error) {
	if intervalMinutes <= 0 {
		return nil, fmt.Errorf("interval must be positive")
	}
	cur, err := time.Parse(clockLayout, start)
	if err != nil {
		return nil, fmt.Errorf("invalid start time %q: %w", start, err)
	}
	endTime, err := time.Parse(clockLayout, end)
	if err != nil {
		return nil, fmt.Errorf("invalid end time %q: %w", end, err)
	}

	var times []string
	for !cur.After(endTime) {
		times = append(times, cur.Format(clockLayout))
		cur = cur.Add(time.Duration(intervalMinutes) * time.Minute)
	}
	return times, nil
}

// addTripTime pairs each departure with an arrival tripDuration minutes later.
func addTripTime(departures []string, tripDuration int) []models.ScheduleEntry {
	out := make([]models.ScheduleEntry, 0, len(departures))
	for _, d := range departures {
		dep, err := time.Parse(clockLayout, d)
		if err != nil {
			continue
		}
		arr := dep.Add(time.Duration(tripDuration) * time.Minute)
		out = append(out, models.ScheduleEntry{
			Departure: d,
			Arrival:   arr.Format(clockLayout),
		})
	}
	return out
}

// --- Timetable lookup used by the time-aware trip planner --------------------

// Departure statuses returned by nextDepartureAfter.
const (
	departureOK = "ok"
	// departureUntimetabled means the line publishes no timetable at all.
	departureUntimetabled = "no_timetable"
	// departureClosed means the line publishes a timetable but not for this
	// service day — Line 2 on a public holiday.
	departureClosed = "closed"
	// departureServiceEnded means the last train of the day has already left.
	departureServiceEnded = "service_ended"
)

// nextDepartureAfter returns the first scheduled departure from a station, in
// the given direction, at or after t. It reads the same per-line timetables
// CalculateSchedule uses, so a trip plan and a timetable never disagree about
// when a train runs.
func nextDepartureAfter(s models.RichStation, forward, holiday bool, t time.Time) (time.Time, string) {
	// Timetables are keyed by station name within a line. The lookup is scoped
	// to the station's own line because the interchange carries the same name
	// on both lines, and امام حسین on Line 2 must not inherit Line 1's trains.
	table, headway, err := lineTimetable(s.LineID, forward, holiday)
	switch {
	case errors.Is(err, errLineClosed):
		return time.Time{}, departureClosed
	case err != nil:
		return time.Time{}, departureUntimetabled
	}
	tr, ok := table[s.Name]
	if !ok {
		return time.Time{}, departureUntimetabled
	}
	times, err := generateTimes(tr.Start, tr.End, headway)
	if err != nil {
		return time.Time{}, departureUntimetabled
	}
	for _, ts := range times {
		dep, err := time.Parse(clockLayout, ts)
		if err != nil {
			continue
		}
		if !dep.Before(t) {
			return dep, departureOK
		}
	}
	return time.Time{}, departureServiceEnded
}
