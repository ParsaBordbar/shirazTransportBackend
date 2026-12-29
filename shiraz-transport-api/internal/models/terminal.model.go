package models

// Terminal is one intercity passenger terminal (پایانه مسافربری).
type Terminal struct {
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
	// BusStopIDs are the city bus stops known to stand at the terminal. They
	// reference the bus network indexed from busStops.json and busRoutes.json.
	BusStopIDs []string `json:"bus_stop_ids,omitempty"`
}

// Located reports whether the terminal carries coordinates.
func (t Terminal) Located() bool { return t.Lat != 0 || t.Lon != 0 }

// TerminalInfo is a terminal with the city bus routes calling at its linked
// stops resolved from the bus index.
type TerminalInfo struct {
	Terminal
	BusRoutes []string `json:"bus_routes"`
}

// TerminalList is terminals.json: the optional city-pack file.
type TerminalList struct {
	Source      string     `json:"source"`
	SourceEn    string     `json:"source_en"`
	LastUpdated string     `json:"last_updated"`
	Notes       []string   `json:"notes"`
	Terminals   []Terminal `json:"terminals"`
}

type TerminalsResponse struct {
	Source      string         `json:"source"`
	SourceEn    string         `json:"source_en"`
	LastUpdated string         `json:"last_updated"`
	Notes       []string       `json:"notes"`
	Query       string         `json:"query,omitempty"`
	Count       int            `json:"count"`
	Terminals   []TerminalInfo `json:"terminals"`
}

type NearbyTerminal struct {
	Terminal         TerminalInfo `json:"terminal"`
	DistanceMeters   int          `json:"distance_meters"`
	WalkingMinutes   int          `json:"walking_minutes"`
	BearingDegrees   int          `json:"bearing_degrees"`
	CompassDirection string       `json:"compass_direction"`
}

type NearbyTerminalsResponse struct {
	Lat          float64          `json:"lat"`
	Lon          float64          `json:"lon"`
	RadiusMeters int              `json:"radius_meters"`
	Count        int              `json:"count"`
	Terminals    []NearbyTerminal `json:"terminals"`
}
