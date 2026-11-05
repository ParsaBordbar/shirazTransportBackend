package models

type MetroLineInfo struct {
	ID           string `json:"id"`
	Number       int    `json:"number"`
	Name         string `json:"name"`
	NameEn       string `json:"name_en"`
	Color        string `json:"color"`
	Status       string `json:"status"`
	From         string `json:"from"`
	FromEn       string `json:"from_en"`
	To           string `json:"to"`
	ToEn         string `json:"to_en"`
	StationCount int    `json:"station_count"`
	// SegmentMinutes is the ride time of each hop, in station order, so it has one
	// entry fewer than the line has stations. Without it every hop costs the city's
	// default_segment_minutes. store.TravelMinutes is the only reader that matters.
	SegmentMinutes         []int   `json:"segment_minutes,omitempty"`
	LengthKm               float64 `json:"length_km"`
	Direction              string  `json:"direction"`
	Operator               string  `json:"operator"`
	OperatorEn             string  `json:"operator_en"`
	WeekdayFirstTrain      *string `json:"weekday_first_train"`
	WeekdayLastTrain       *string `json:"weekday_last_train"`
	HolidayFirstTrain      *string `json:"holiday_first_train"`
	HolidayLastTrain       *string `json:"holiday_last_train"`
	FrequencyPeakMin       *int    `json:"frequency_peak_min"`
	FrequencyOffpeakMin    *int    `json:"frequency_offpeak_min"`
	OpenedYear             *int    `json:"opened_year"`
	ExpectedCompletionYear *int    `json:"expected_completion_year,omitempty"`
	Description            string  `json:"description"`
	DescriptionEn          string  `json:"description_en"`
	// Connections is derived by store.Build from the station dataset's
	// interchange declarations, not hand-maintained in lines.json — the two
	// would drift the moment a station is added.
	Connections []LineConnection `json:"connections"`
}

// LineConnection is one interchange between this line and another: the station
// a rider changes at on this line, and the station they arrive at on the other.
type LineConnection struct {
	LineID        string `json:"line_id"`
	LineName      string `json:"line_name"`
	LineNameEn    string `json:"line_name_en"`
	StationID     string `json:"station_id"`
	StationName   string `json:"station_name"`
	StationNameEn string `json:"station_name_en"`
	// The paired station on the other line. At a shared-name interchange like
	// Imam Hussein the names match, but they are distinct station records.
	ToStationID     string `json:"to_station_id"`
	ToStationName   string `json:"to_station_name"`
	ToStationNameEn string `json:"to_station_name_en"`
	TransferMinutes int    `json:"transfer_minutes"`
}

type MetroLinesList struct {
	Lines []MetroLineInfo `json:"lines"`
}

// LineStation is a station as served by /lines/:lineId/stations, with the connections made at it.
type LineStation struct {
	RichStation
	Connections []LineConnection `json:"connections,omitempty"`
}
