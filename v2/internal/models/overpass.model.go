package models


type OverpassStation struct {
	OsmID      int64             `json:"osm_id"`
	Lat        float64           `json:"lat"`
	Lon        float64           `json:"lon"`
	Name       string            `json:"name"`
	NameEn     string            `json:"name_en"`
	NameFa     string            `json:"name_fa"`
	Line       string            `json:"line"`
	Network    string            `json:"network"`
	Operator   string            `json:"operator"`
	Wheelchair string            `json:"wheelchair"`
	Level      string            `json:"level"`
	Tags       map[string]string `json:"tags"`
}

type MetroLine struct {
	OsmID    int64             `json:"osm_id"`
	Name     string            `json:"name"`
	NameEn   string            `json:"name_en"`
	Ref      string            `json:"ref"`
	Colour   string            `json:"colour"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Operator string            `json:"operator"`
	Network  string            `json:"network"`
	StopIDs  []int64           `json:"stop_ids"`
	Tags     map[string]string `json:"tags"`
}

type StationEntrance struct {
	OsmID      int64             `json:"osm_id"`
	Lat        float64           `json:"lat"`
	Lon        float64           `json:"lon"`
	Name       string            `json:"name"`
	Ref        string            `json:"ref"`
	Wheelchair string            `json:"wheelchair"`
	Tags       map[string]string `json:"tags"`
}

type NearbyAmenity struct {
	OsmID int64             `json:"osm_id"`
	Lat   float64           `json:"lat"`
	Lon   float64           `json:"lon"`
	Name  string            `json:"name"`
	Kind  string            `json:"kind"`
	Tags  map[string]string `json:"tags"`
}