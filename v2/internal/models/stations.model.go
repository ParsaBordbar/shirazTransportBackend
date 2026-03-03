package models

type TimeRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type MetroStationsList struct {
	StationsList               []string             `json:"stationsList"`
}
