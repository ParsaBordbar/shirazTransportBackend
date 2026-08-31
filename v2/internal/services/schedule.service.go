package services

import (
	"fmt"
	"sort"
	"time"

	"shirazMetro/internal/configs"
	"shirazMetro/internal/models"
	"shirazMetro/internal/store"
)

const clockLayout = "15:04"

// departureInterval is the headway used to expand a station's first/last train
// window into individual departures.
const departureInterval = 5

// timetabledLine is the only line the schedule dataset covers. Line 2 is still
// under construction and publishes no first/last train.
const timetabledLine = "line1"

// CalculateSchedule computes the per-train timetable between two Line 1 stations,
// identified by their IDs (e.g. "L1-01"). It is a faithful port of the v1
// schedules/calculate controller: pick the directional (forward/backward,
// weekday/holiday) timetable, generate departures from the origin every 5
// minutes between its first and last train, then offset each by the trip
// duration to get the arrival at the destination.
//
// Schedule data only exists for Line 1, so both stations must be on line1.
func CalculateSchedule(originID, destID string, holiday bool) (*models.ScheduleCalcResponse, error) {
	return CalculateScheduleOn(originID, destID, &holiday, time.Now().In(Tehran()))
}

// CalculateScheduleOn is CalculateSchedule with the service day resolved from the calendar
// when holiday is nil.
func CalculateScheduleOn(originID, destID string, holiday *bool, on time.Time) (*models.ScheduleCalcResponse, error) {
	day := ServiceOn(on)
	if holiday != nil {
		day = overrideService(day, *holiday)
	}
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
	if origin.LineID != "line1" || dest.LineID != "line1" {
		return nil, fmt.Errorf("schedule is only available for line 1")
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

	table, err := timetableFor(isForward, holiday)
	if err != nil {
		return nil, err
	}

	tr, ok := table[origin.Name]
	if !ok {
		return nil, fmt.Errorf("no schedule data for station %q", origin.Name)
	}

	departures, err := generateTimes(tr.Start, tr.End, departureInterval)
	if err != nil {
		return nil, err
	}

	return &models.ScheduleCalcResponse{
		StartStation:       origin.Name,
		DestinationStation: dest.Name,
		Schedule:           addTripTime(departures, tripDuration),
		TripDuration:       tripDuration,
	}, nil
}

// timetableFor selects one of the four Line 1 timetables.
func timetableFor(isForward, holiday bool) (map[string]models.TimeRange, error) {
	sched := configs.MetroSchedules
	var table map[string]models.TimeRange
	switch {
	case holiday && isForward:
		table = sched.ScheduleTimesHolidayForward
	case holiday && !isForward:
		table = sched.ScheduleTimesHolidayBackward
	case !holiday && isForward:
		table = sched.ScheduleTimesForward
	default:
		table = sched.ScheduleTimesBackward
	}
	if len(table) == 0 {
		return nil, fmt.Errorf("timetable not loaded")
	}
	return table, nil
}

// NextTrains returns the upcoming departures from a station in both directions,
// starting at the given wall-clock time. limit caps the departures per
// direction.
func NextTrains(stationID, at string, holiday bool, limit int) (*models.NextTrainsResponse, error) {
	return NextTrainsOn(stationID, at, &holiday, limit, time.Now().In(Tehran()))
}

// NextTrainsOn is NextTrains with the service day resolved from the calendar when holiday is nil.
func NextTrainsOn(stationID, at string, holiday *bool, limit int, on time.Time) (*models.NextTrainsResponse, error) {
	day := ServiceOn(on)
	if holiday != nil {
		day = overrideService(day, *holiday)
	}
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
	day.Closed = !timetableExistsFor(holiday)
	return day
}

func nextTrains(stationID, at string, holiday bool, limit int) (*models.NextTrainsResponse, error) {
	s, ok := stationByID(stationID)
	if !ok {
		return nil, fmt.Errorf("station not found: %s", stationID)
	}
	if s.LineID != "line1" {
		return nil, fmt.Errorf("timetable data is only available for line 1")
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

		table, err := timetableFor(d.forward, holiday)
		if err != nil {
			return nil, err
		}
		tr, ok := table[s.Name]
		if !ok {
			continue
		}
		times, err := generateTimes(tr.Start, tr.End, departureInterval)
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
	// departureUntimetabled means the line publishes no timetable at all. Line 2
	// is under construction, so its stations have no first/last train.
	departureUntimetabled = "no_timetable"
	// departureServiceEnded means the last train of the day has already left.
	departureServiceEnded = "service_ended"
)

// nextDepartureAfter returns the first scheduled departure from a station, in
// the given direction, at or after t. It reads the same four Line 1 timetables
// CalculateSchedule uses, so a trip plan and a timetable never disagree about
// when a train runs.
func nextDepartureAfter(s models.RichStation, forward, holiday bool, t time.Time) (time.Time, string) {
	// The timetables are keyed by station name, and the interchange carries the
	// same name on both lines — so a line-2 station would otherwise match the
	// line-1 entry for امام حسین and inherit a timetable it does not have.
	if s.LineID != timetabledLine {
		return time.Time{}, departureUntimetabled
	}
	table, err := timetableFor(forward, holiday)
	if err != nil {
		return time.Time{}, departureUntimetabled
	}
	tr, ok := table[s.Name]
	if !ok {
		return time.Time{}, departureUntimetabled
	}
	times, err := generateTimes(tr.Start, tr.End, departureInterval)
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
