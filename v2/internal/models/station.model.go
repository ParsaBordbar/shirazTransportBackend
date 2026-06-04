package models

type RichStation struct {
	ID             string   `json:"id"`
	LineID         string   `json:"line_id"`
	Order          int      `json:"order"`
	Name           string   `json:"name"`
	NameEn         string   `json:"name_en"`
	Lat            float64  `json:"lat"`
	Lon            float64  `json:"lon"`
	Wheelchair     string   `json:"wheelchair"`
	Interchange    bool     `json:"interchange"`
	InterchangeWith []string `json:"interchange_with,omitempty"`
	Landmarks      []string `json:"landmarks"`
}

type RichStationsList struct {
	StationsList []RichStation `json:"stationsList"`
}
