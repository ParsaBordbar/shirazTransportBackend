package models

type MetroLineInfo struct {
	ID                     string   `json:"id"`
	Number                 int      `json:"number"`
	Name                   string   `json:"name"`
	NameEn                 string   `json:"name_en"`
	Color                  string   `json:"color"`
	Status                 string   `json:"status"`
	From                   string   `json:"from"`
	FromEn                 string   `json:"from_en"`
	To                     string   `json:"to"`
	ToEn                   string   `json:"to_en"`
	StationCount           int      `json:"station_count"`
	LengthKm               float64  `json:"length_km"`
	Direction              string   `json:"direction"`
	Operator               string   `json:"operator"`
	OperatorEn             string   `json:"operator_en"`
	WeekdayFirstTrain      *string  `json:"weekday_first_train"`
	WeekdayLastTrain       *string  `json:"weekday_last_train"`
	HolidayFirstTrain      *string  `json:"holiday_first_train"`
	HolidayLastTrain       *string  `json:"holiday_last_train"`
	FrequencyPeakMin       *int     `json:"frequency_peak_min"`
	FrequencyOffpeakMin    *int     `json:"frequency_offpeak_min"`
	OpenedYear             *int     `json:"opened_year"`
	ExpectedCompletionYear *int     `json:"expected_completion_year,omitempty"`
	Description            string   `json:"description"`
	DescriptionEn          string   `json:"description_en"`
}

type MetroLinesList struct {
	Lines []MetroLineInfo `json:"lines"`
}
