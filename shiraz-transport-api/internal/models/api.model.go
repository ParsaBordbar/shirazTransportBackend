package models

// APIError is the shape every error response uses.
type APIError struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

// Health is the liveness/readiness payload used by platform health checks.
type Health struct {
	// City is the city pack this instance serves.
	City          string `json:"city"`
	Status        string `json:"status"`
	Version       string `json:"version"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	Stations      int    `json:"stations"`
	Lines         int    `json:"lines"`
	OSMCached     int    `json:"osm_cached_stations"`
	BusRoutes     int    `json:"bus_routes"`
	BusStops      int    `json:"bus_stops"`
	Terminals     int    `json:"terminals"`
	RailStations  int    `json:"rail_stations"`
	// History is the route-history store's state: "disabled" (no REDIS_URL),
	// "connecting" (Redis not reached yet), "ok" or "unreachable".
	History   string `json:"history"`
	Timestamp string `json:"timestamp"`
}

// SearchHit is one station matched by the search endpoint.
type SearchHit struct {
	Station   RichStation `json:"station"`
	Score     int         `json:"score"`
	MatchedOn string      `json:"matched_on"`
	Matched   string      `json:"matched_value"`
}

// SearchResponse wraps the search results.
type SearchResponse struct {
	Query   string      `json:"query"`
	Count   int         `json:"count"`
	Results []SearchHit `json:"results"`
}

// NearbyStation is a station together with its distance from a query point.
type NearbyStation struct {
	Station          RichStation `json:"station"`
	DistanceMeters   int         `json:"distance_meters"`
	WalkingMinutes   int         `json:"walking_minutes"`
	BearingDegrees   int         `json:"bearing_degrees"`
	CompassDirection string      `json:"compass_direction"`
}

// NearbyResponse wraps a proximity query.
type NearbyResponse struct {
	Lat          float64         `json:"lat"`
	Lon          float64         `json:"lon"`
	RadiusMeters int             `json:"radius_meters"`
	Count        int             `json:"count"`
	Stations     []NearbyStation `json:"stations"`
}

// StationNeighbors describes what is directly reachable from a station.
type StationNeighbors struct {
	Station     RichStation   `json:"station"`
	Previous    *RichStation  `json:"previous"`
	Next        *RichStation  `json:"next"`
	Interchange []RichStation `json:"interchange"`
	IsTerminus  bool          `json:"is_terminus"`
}

// NextTrain is a single upcoming departure from a station.
type NextTrain struct {
	Departure   string `json:"departure"`
	Direction   string `json:"direction"`
	TowardID    string `json:"toward_id"`
	TowardName  string `json:"toward_name"`
	MinutesAway int    `json:"minutes_away"`
}

// NextTrainsResponse lists the upcoming departures in both directions.
type NextTrainsResponse struct {
	StationID   string      `json:"station_id"`
	StationName string      `json:"station_name"`
	At          string      `json:"at"`
	Holiday     bool        `json:"holiday"`
	Service     string      `json:"service"`
	Departures  []NextTrain `json:"departures"`
	Day         *ServiceDay `json:"day,omitempty"`
	// Note explains an empty departure list, e.g. the line does not run on
	// the requested service day.
	Note string `json:"note,omitempty"`
}

// NetworkStats is the computed summary of the whole network.
type NetworkStats struct {
	Lines                int                `json:"lines"`
	OperationalLines     int                `json:"operational_lines"`
	Stations             int                `json:"stations"`
	OperationalStations  int                `json:"operational_stations"`
	Interchanges         int                `json:"interchanges"`
	WheelchairAccessible int                `json:"wheelchair_accessible_stations"`
	TotalLengthKm        float64            `json:"total_length_km"`
	NetworkSpanKm        float64            `json:"network_span_km"`
	Landmarks            int                `json:"indexed_landmarks"`
	Neighborhoods        int                `json:"indexed_neighborhoods"`
	FareProducts         int                `json:"fare_products"`
	CheapestFare         int                `json:"cheapest_fare"`
	Currency             string             `json:"currency,omitempty"`
	CheapestFareToman    int                `json:"cheapest_fare_toman,omitempty"`
	PerLine              []LineStats        `json:"per_line"`
	BoundingBox          NetworkBoundingBox `json:"bounding_box"`
}

// LineStats is the computed summary of a single line.
type LineStats struct {
	LineID             string  `json:"line_id"`
	NameEn             string  `json:"name_en"`
	Status             string  `json:"status"`
	Stations           int     `json:"stations"`
	Interchanges       int     `json:"interchanges"`
	LengthKm           float64 `json:"length_km"`
	EndToEndMinutes    int     `json:"end_to_end_minutes"`
	AvgHopMinutes      float64 `json:"avg_hop_minutes"`
	AvgStationSpacingM int     `json:"avg_station_spacing_meters"`
}

// GeoJSONGeometry is a GeoJSON geometry object.
type GeoJSONGeometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

// GeoJSONFeature is a GeoJSON feature.
type GeoJSONFeature struct {
	Type       string          `json:"type"`
	ID         string          `json:"id,omitempty"`
	Geometry   GeoJSONGeometry `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

// GeoJSONFeatureCollection is a GeoJSON FeatureCollection, directly consumable
// by Leaflet, Mapbox GL, OpenLayers and QGIS.
type GeoJSONFeatureCollection struct {
	Type     string           `json:"type"`
	Features []GeoJSONFeature `json:"features"`
}
