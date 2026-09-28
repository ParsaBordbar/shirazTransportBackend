package models

type RichStation struct {
	ID     string `json:"id"`
	LineID string `json:"line_id"`
	Order  int    `json:"order"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	// Status is "operational", "under_construction" or "planned"; empty in the
	// dataset means the line's own status.
	Status          string   `json:"status,omitempty"`
	Lat             float64  `json:"lat,omitempty"`
	Lon             float64  `json:"lon,omitempty"`
	Wheelchair      string   `json:"wheelchair"`
	Interchange     bool     `json:"interchange"`
	InterchangeWith []string `json:"interchange_with,omitempty"`
	Landmarks       []string `json:"landmarks"`
	StreetAccess    []string `json:"street_access,omitempty"`
	Neighborhoods   []string `json:"neighborhoods,omitempty"`
	// OSMNodeID is the OpenStreetMap node the coordinates were taken from, so a
	// map client can link back to the source and a later edit can be re-checked
	// against it rather than re-guessed.
	OSMNodeID int64 `json:"osm_node_id,omitempty"`
}

type RichStationsList struct {
	StationsList []RichStation `json:"stationsList"`
}
