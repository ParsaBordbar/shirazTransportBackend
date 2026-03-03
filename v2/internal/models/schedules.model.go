package models

type MetroSchedules struct {
	ScheduleTimesForward       map[string]TimeRange `json:"scheduleTimesForward"`
	ScheduleTimesHolidayForward map[string]TimeRange `json:"scheduleTimesHolidayForward"`
	ScheduleTimesBackward      map[string]TimeRange `json:"scheduleTimesBackward"`
	ScheduleTimesHolidayBackward map[string]TimeRange `json:"scheduleTimesHolidayBackward"`
}