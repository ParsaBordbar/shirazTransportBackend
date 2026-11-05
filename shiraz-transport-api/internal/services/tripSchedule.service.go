package services

import (
	"time"

	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

// A trip plan answers "how long does this take"; a rider also needs "when do I
// leave and when do I arrive". Those were two disconnected endpoints — /trip
// returned minutes, /schedules returned departures — leaving every client to
// join them itself and get the transfer arithmetic wrong.
//
// ScheduleTrip walks the finished plan leg by leg, looking up the first train
// after the rider is on the platform, so waiting time (the part /trip never
// reported) lands in the total.
//
// None of this is cached. The base plan is, but a departure time is a wall
// clock, which is exactly the unbounded key space memo.go warns about: caching
// per minute per pair would mint 1440 × stations² entries. The overlay is a few
// map lookups over an already-cached plan, so there is nothing worth caching.

// ScheduleTripOn is ScheduleTrip with the service day resolved from the calendar
// for the date on, unless holiday forces one. /trip used to take the timetable
// from the caller alone, so on a public holiday it boarded riders onto a line
// that /schedules/next correctly reported closed.
func ScheduleTripOn(plan *models.TripPlan, departAfter string, walkMinutes int, holiday *bool, on time.Time) (*models.TripSchedule, error) {
	day := resolveServiceDay(on, holiday)
	sched, err := ScheduleTrip(plan, departAfter, walkMinutes, day.Holiday)
	if err != nil {
		return nil, err
	}
	sched.Day = &day
	return sched, nil
}

// ScheduleTrip places a plan on the clock for a rider leaving at departAfter
// ("HH:MM", empty meaning now in the city's timezone) with walkMinutes to reach
// the platform. The plan is read, never modified — it is the shared cached value.
//
// The walk is added here, on the clock itself, rather than to the "HH:MM" string:
// a rider leaving at 23:58 reaches the platform after midnight, past the last
// train, and formatting that back to "00:10" would wrap it to the start of the
// same day's timetable and quote a six-hour wait for the first morning train.
func ScheduleTrip(plan *models.TripPlan, departAfter string, walkMinutes int, holiday bool) (*models.TripSchedule, error) {
	start, err := parseClock(departAfter)
	if err != nil {
		return nil, err
	}
	start = start.Add(time.Duration(walkMinutes) * time.Minute)

	sched := &models.TripSchedule{
		DepartAfter: start.Format(clockLayout),
		Service:     serviceLabel(holiday),
		Timetabled:  true,
		Steps:       make([]models.StepTimes, 0, len(plan.Steps)),
	}

	cursor := start
	boarded := false

	for i, step := range plan.Steps {
		from, okFrom := stationByID(step.From)
		to, okTo := stationByID(step.To)
		if !okFrom || !okTo {
			continue
		}

		st := models.StepTimes{From: step.From, To: step.To, Line: step.Line}

		dep, status := nextDepartureAfter(from, to.Order > from.Order, holiday, cursor)
		switch status {
		case departureOK:
			st.Timetabled = true
			st.WaitMinutes = int(dep.Sub(cursor).Minutes())
			cursor = dep
		case departureServiceEnded:
			// Reporting a fabricated time here would be worse than reporting
			// none: the rider would set out for a train that has stopped running.
			sched.Timetabled = false
			sched.Note = "the last train from " + from.NameEn + " has already left for the day"
			return sched, nil
		case departureClosed:
			// The line does not run on this service day at all (Line 2 closes
			// on public holidays), so there is no train to wait for.
			sched.Timetabled = false
			sched.Note = closedNote(step.Line, holiday)
			return sched, nil
		default: // departureUntimetabled
			// A line with no published timetable gets the best honest answer,
			// "as soon as you get there" — flagged, so a client can present it
			// as an estimate rather than a departure.
			st.Timetabled = false
			st.Note = "no published timetable for " + step.Line + "; assumes no wait"
			sched.Timetabled = false
		}

		st.Board = cursor.Format(clockLayout)
		if !boarded {
			sched.BoardAt = st.Board
			sched.WaitMinutes = int(cursor.Sub(start).Minutes())
			boarded = true
		}

		cursor = cursor.Add(time.Duration(step.Minutes) * time.Minute)
		st.Arrive = cursor.Format(clockLayout)
		sched.Steps = append(sched.Steps, st)

		// Walking between platforms happens after alighting and before the next
		// train is looked up, so the transfer cost is charged here rather than
		// being folded into either ride.
		if i < len(plan.Steps)-1 {
			cursor = cursor.Add(time.Duration(store.TransferMinutes()) * time.Minute)
		}
	}

	if !boarded {
		return sched, nil
	}

	sched.ArriveAt = cursor.Format(clockLayout)
	sched.TotalMinutes = int(cursor.Sub(start).Minutes())
	return sched, nil
}
