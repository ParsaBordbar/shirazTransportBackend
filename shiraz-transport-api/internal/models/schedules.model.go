package models

// TimeRange is a first and last train, as "HH:MM".
type TimeRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// MetroSchedules is one line's published timetable: the first and last train
// from each station in each direction, expanded into departures every
// HeadwayMinutes. A service (weekday or holiday) with no stations means the
// line does not run that day — Line 2 closes on public holidays.
type MetroSchedules struct {
	HeadwayMinutes               int                  `json:"headway_minutes"`
	ScheduleTimesForward         map[string]TimeRange `json:"scheduleTimesForward"`
	ScheduleTimesHolidayForward  map[string]TimeRange `json:"scheduleTimesHolidayForward"`
	ScheduleTimesBackward        map[string]TimeRange `json:"scheduleTimesBackward"`
	ScheduleTimesHolidayBackward map[string]TimeRange `json:"scheduleTimesHolidayBackward"`
}

// ScheduleEntry is one train run: when it leaves the origin and reaches the destination.
type ScheduleEntry struct {
	Departure string `json:"departure"`
	Arrival   string `json:"arrival"`
}

// ScheduleCalcResponse is the computed timetable between two stations.
type ScheduleCalcResponse struct {
	StartStation       string          `json:"startStation"`
	DestinationStation string          `json:"destinationStation"`
	Schedule           []ScheduleEntry `json:"schedule"`
	TripDuration       int             `json:"tripDuration"`
	// HeadwayMinutes is the gap between the departures listed in Schedule.
	HeadwayMinutes int         `json:"headway_minutes"`
	Day            *ServiceDay `json:"day,omitempty"`
	// Note explains an empty schedule, e.g. the line does not run on the
	// requested service day.
	Note string `json:"note,omitempty"`
}

// ServiceFor reports whether the line runs on the given service day: a
// timetable with no stations in either direction is a closed line.
func (m MetroSchedules) ServiceFor(holiday bool) bool {
	if holiday {
		return len(m.ScheduleTimesHolidayForward) > 0 || len(m.ScheduleTimesHolidayBackward) > 0
	}
	return len(m.ScheduleTimesForward) > 0 || len(m.ScheduleTimesBackward) > 0
}

// Direction selects the per-station table for one direction and service day.
func (m MetroSchedules) Direction(forward, holiday bool) map[string]TimeRange {
	switch {
	case holiday && forward:
		return m.ScheduleTimesHolidayForward
	case holiday && !forward:
		return m.ScheduleTimesHolidayBackward
	case !holiday && forward:
		return m.ScheduleTimesForward
	default:
		return m.ScheduleTimesBackward
	}
}
