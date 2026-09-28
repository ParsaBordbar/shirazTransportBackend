package models

type BusStopRecord struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	// Lat/Lon come from OpenStreetMap; both are absent when the stop has not
	// been located yet. CoordMatch says how they were found: "name" when an
	// OSM bus stop with the same name sits on the route (OSMNodeID is that
	// node), "order" when the position was inferred from the stop's place in
	// the sequence between two named matches — right road, roughly right spot.
	Lat            float64 `json:"lat,omitempty"`
	Lon            float64 `json:"lon,omitempty"`
	CoordMatch     string  `json:"coord_match,omitempty"`
	OSMNodeID      int64   `json:"osm_node_id,omitempty"`
	MetroStationID string  `json:"metro_station_id,omitempty"`
}

// Located reports whether the stop carries coordinates.
func (s BusStopRecord) Located() bool { return s.Lat != 0 || s.Lon != 0 }

type BusStopList struct {
	Source      string          `json:"source"`
	SourceEn    string          `json:"source_en"`
	LastUpdated string          `json:"last_updated"`
	Notes       []string        `json:"notes"`
	Stops       []BusStopRecord `json:"stops"`
}

type BusStopInfo struct {
	BusStopRecord
	Routes []string `json:"routes"`
}

type BusRouteStop struct {
	Order          int     `json:"order"`
	StopID         string  `json:"stop_id"`
	Name           string  `json:"name"`
	Lat            float64 `json:"lat,omitempty"`
	Lon            float64 `json:"lon,omitempty"`
	MetroStationID string  `json:"metro_station_id,omitempty"`
}

type BusRoute struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	From   string `json:"from"`
	To     string `json:"to"`
	// Source is "operator" for a route transcribed from the published table
	// and "osm" for one that exists only in OpenStreetMap.
	Source         string         `json:"source"`
	OSMRelationIDs []int64        `json:"osm_relation_ids,omitempty"`
	LengthKm       float64        `json:"length_km,omitempty"`
	StopCount      int            `json:"stop_count"`
	Stops          []BusRouteStop `json:"stops"`
	MetroStations  []string       `json:"metro_stations"`
}

type BusRouteSummary struct {
	ID            string   `json:"id"`
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	NameEn        string   `json:"name_en"`
	From          string   `json:"from"`
	To            string   `json:"to"`
	Source        string   `json:"source"`
	LengthKm      float64  `json:"length_km,omitempty"`
	StopCount     int      `json:"stop_count"`
	MetroStations []string `json:"metro_stations"`
}

// BusShape is one direction of a route, taken from the OpenStreetMap route
// relation. Parts holds one polyline of [lon, lat] points; a shape has more
// than one part where the relation has a gap, so nothing is drawn across it.
type BusShape struct {
	RouteID       string         `json:"route_id"`
	OSMRelationID int64          `json:"osm_relation_id"`
	Direction     string         `json:"direction"`
	From          string         `json:"from"`
	To            string         `json:"to"`
	LengthKm      float64        `json:"length_km"`
	Parts         [][][2]float64 `json:"parts"`
}

type BusGeometryList struct {
	Source      string     `json:"source"`
	SourceEn    string     `json:"source_en"`
	LastUpdated string     `json:"last_updated"`
	Notes       []string   `json:"notes"`
	Shapes      []BusShape `json:"shapes"`
}

// BusNearbyStop is a located bus stop with its distance from a query point.
type BusNearbyStop struct {
	Stop             BusStopInfo `json:"stop"`
	DistanceMeters   int         `json:"distance_meters"`
	WalkingMinutes   int         `json:"walking_minutes"`
	BearingDegrees   int         `json:"bearing_degrees"`
	CompassDirection string      `json:"compass_direction"`
}

type BusNearbyResponse struct {
	Lat          float64         `json:"lat"`
	Lon          float64         `json:"lon"`
	RadiusMeters int             `json:"radius_meters"`
	Count        int             `json:"count"`
	Stops        []BusNearbyStop `json:"stops"`
}

type BusRouteList struct {
	Source      string     `json:"source"`
	SourceEn    string     `json:"source_en"`
	LastUpdated string     `json:"last_updated"`
	Notes       []string   `json:"notes"`
	Routes      []BusRoute `json:"routes"`
}

type BusRoutesResponse struct {
	Source      string            `json:"source"`
	SourceEn    string            `json:"source_en"`
	LastUpdated string            `json:"last_updated"`
	Notes       []string          `json:"notes"`
	Count       int               `json:"count"`
	Routes      []BusRouteSummary `json:"routes"`
}

type BusStopsResponse struct {
	Query string        `json:"query,omitempty"`
	Count int           `json:"count"`
	Stops []BusStopInfo `json:"stops"`
}

// BusMetroStop is a bus stop serving a metro station. Link is "verified" when
// the dataset ties the stop to the station by hand, "nearby" when it was found
// within walking distance of the station's coordinates.
type BusMetroStop struct {
	BusStopInfo
	Link           string `json:"link"`
	DistanceMeters int    `json:"distance_meters,omitempty"`
	WalkingMinutes int    `json:"walking_minutes,omitempty"`
}

type BusMetroConnection struct {
	Station      RichStation    `json:"station"`
	RadiusMeters int            `json:"radius_meters"`
	Stops        []BusMetroStop `json:"stops"`
	Routes       []string       `json:"routes"`
}

type BusStopRef struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat,omitempty"`
	Lon  float64 `json:"lon,omitempty"`
}

// BusTripLeg is one bus ridden. DistanceKm is the straight-line sum between
// successive listed stops — a lower bound on the road distance — and is
// omitted when any stop on the leg has no coordinates.
type BusTripLeg struct {
	RouteID    string       `json:"route_id"`
	RouteName  string       `json:"route_name"`
	DistanceKm float64      `json:"distance_km,omitempty"`
	Stops      []BusStopRef `json:"stops"`
}

type BusTrip struct {
	From       BusStopRef   `json:"from"`
	To         BusStopRef   `json:"to"`
	Transfers  int          `json:"transfers"`
	DistanceKm float64      `json:"distance_km,omitempty"`
	Legs       []BusTripLeg `json:"legs"`
}
