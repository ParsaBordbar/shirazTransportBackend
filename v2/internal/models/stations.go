package models

type TimeRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type MetroConfig struct {
	StationsList               []string             `json:"stationsList"`
	ScheduleTimesForward       map[string]TimeRange `json:"scheduleTimesForward"`
	ScheduleTimesHolidayForward map[string]TimeRange `json:"scheduleTimesHolidayForward"`
	ScheduleTimesBackward      map[string]TimeRange `json:"scheduleTimesBackward"`
	ScheduleTimesHolidayBackward map[string]TimeRange `json:"scheduleTimesHolidayBackward"`
}