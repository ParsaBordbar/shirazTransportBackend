package models

// RailwayStation is one mainline passenger railway station (ایستگاه راه‌آهن).
// Metro and light-rail stations live in the metro station datasets; this record
// describes national rail.
type RailwayStation struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	NameEn  string   `json:"name_en"`
	Aliases []string `json:"aliases,omitempty"`
	Lat     float64  `json:"lat"`
	Lon     float64  `json:"lon"`
	// OSMType ("node", "way" or "relation") and OSMID identify the
	// OpenStreetMap feature the coordinates were taken from, so a later edit
	// can be re-checked against the source instead of re-guessed.
	OSMType string `json:"osm_type,omitempty"`
	OSMID   int64  `json:"osm_id,omitempty"`
	// Wikidata and Wikipedia carry the station's encyclopedia identifiers,
	// when OpenStreetMap has them, for provenance and further reading.
	Wikidata  string `json:"wikidata,omitempty"`
	Wikipedia string `json:"wikipedia,omitempty"`
	// MetroStationID is the metro station serving this railway station, if one
	// exists or is planned. It references the station index from stations/*.json.
	MetroStationID string `json:"metro_station_id,omitempty"`
	// BusStopIDs are the city bus stops known to stand at the railway station.
	// They reference the bus network indexed from busStops.json and busRoutes.json.
	BusStopIDs []string `json:"bus_stop_ids,omitempty"`
}

// Located reports whether the station carries coordinates.
func (s RailwayStation) Located() bool { return s.Lat != 0 || s.Lon != 0 }

// RailwayStationInfo is a railway station with the city bus routes calling at
// its linked stops resolved from the bus index.
type RailwayStationInfo struct {
	RailwayStation
	BusRoutes []string `json:"bus_routes"`
}

// RailwayStationList is railStations.json: the optional city-pack file.
type RailwayStationList struct {
	Source      string           `json:"source"`
	SourceEn    string           `json:"source_en"`
	LastUpdated string           `json:"last_updated"`
	Notes       []string         `json:"notes"`
	Stations    []RailwayStation `json:"stations"`
}

type RailwayStationsResponse struct {
	Source      string               `json:"source"`
	SourceEn    string               `json:"source_en"`
	LastUpdated string               `json:"last_updated"`
	Notes       []string             `json:"notes"`
	Query       string               `json:"query,omitempty"`
	Count       int                  `json:"count"`
	Stations    []RailwayStationInfo `json:"stations"`
}

type NearbyRailwayStation struct {
	Station          RailwayStationInfo `json:"station"`
	DistanceMeters   int                `json:"distance_meters"`
	WalkingMinutes   int                `json:"walking_minutes"`
	BearingDegrees   int                `json:"bearing_degrees"`
	CompassDirection string             `json:"compass_direction"`
}

type NearbyRailwayStationsResponse struct {
	Lat          float64                `json:"lat"`
	Lon          float64                `json:"lon"`
	RadiusMeters int                    `json:"radius_meters"`
	Count        int                    `json:"count"`
	Stations     []NearbyRailwayStation `json:"stations"`
}
