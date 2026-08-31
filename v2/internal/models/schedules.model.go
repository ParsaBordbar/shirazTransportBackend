package models

type MetroSchedules struct {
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
	Day                *ServiceDay     `json:"day,omitempty"`
}
