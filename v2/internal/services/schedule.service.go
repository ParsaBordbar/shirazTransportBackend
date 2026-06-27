package services

import (
	"fmt"
	"time"

	"shirazMetro/internal/configs"
	"shirazMetro/internal/models"
)

// CalculateSchedule computes the per-train timetable between two Line 1 stations,
// identified by their IDs (e.g. "L1-01"). It is a faithful port of the v1
// schedules/calculate controller: pick the directional (forward/backward,
// weekday/holiday) timetable, generate departures from the origin every 5
// minutes between its first and last train, then offset each by the trip
// duration to get the arrival at the destination.
//
// Schedule data only exists for Line 1, so both stations must be on line1.
func CalculateSchedule(originID, destID string, holiday bool) (*models.ScheduleCalcResponse, error) {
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

	// Station order is 1-based; the v1 algorithm's magic indices are 0-based, so
	// index = order - 1.
	startIdx := origin.Order - 1
	destIdx := dest.Order - 1
	isForward := startIdx < destIdx

	tripDuration := calculateTripTime(startIdx, destIdx, isForward)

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

	tr, ok := table[origin.Name]
	if !ok {
		return nil, fmt.Errorf("no schedule data for station %q", origin.Name)
	}

	departures, err := generateTimes(tr.Start, tr.End, 5)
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

// calculateTripTime sums the minute cost of each segment between two stations.
// The per-segment costs are not uniform (some hops are longer), so the v1
// algorithm hard-codes the slow segments by index. Ported verbatim.
func calculateTripTime(startIdx, destIdx int, isForward bool) int {
	tripTime := 0
	if isForward {
		for i := startIdx + 1; i <= destIdx; i++ {
			switch {
			case i == 16 || i == 18:
				tripTime += 4
			case i == 17:
				tripTime += 3
			case i == 19:
				tripTime += 1
			default:
				tripTime += 2
			}
		}
	} else {
		for i := startIdx - 1; i >= destIdx; i-- {
			switch {
			case i == 17 || i == 15:
				tripTime += 4
			case i == 12:
				tripTime += 3
			default:
				tripTime += 2
			}
		}
	}
	return tripTime
}

// generateTimes returns "HH:MM" stamps from start to end (inclusive) every
// intervalMinutes.
func generateTimes(start, end string, intervalMinutes int) ([]string, error) {
	layout := "15:04"
	cur, err := time.Parse(layout, start)
	if err != nil {
		return nil, fmt.Errorf("invalid start time %q: %w", start, err)
	}
	endTime, err := time.Parse(layout, end)
	if err != nil {
		return nil, fmt.Errorf("invalid end time %q: %w", end, err)
	}

	var times []string
	for !cur.After(endTime) {
		times = append(times, cur.Format(layout))
		cur = cur.Add(time.Duration(intervalMinutes) * time.Minute)
	}
	return times, nil
}

// addTripTime pairs each departure with an arrival tripDuration minutes later.
func addTripTime(departures []string, tripDuration int) []models.ScheduleEntry {
	layout := "15:04"
	out := make([]models.ScheduleEntry, 0, len(departures))
	for _, d := range departures {
		dep, err := time.Parse(layout, d)
		if err != nil {
			continue
		}
		arr := dep.Add(time.Duration(tripDuration) * time.Minute)
		out = append(out, models.ScheduleEntry{
			Departure: d,
			Arrival:   arr.Format(layout),
		})
	}
	return out
}
