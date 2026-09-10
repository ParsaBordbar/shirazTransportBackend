package models

type BusStopRecord struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Aliases        []string `json:"aliases,omitempty"`
	Lat            float64  `json:"lat,omitempty"`
	Lon            float64  `json:"lon,omitempty"`
	MetroStationID string   `json:"metro_station_id,omitempty"`
}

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
	Order          int    `json:"order"`
	StopID         string `json:"stop_id"`
	Name           string `json:"name"`
	MetroStationID string `json:"metro_station_id,omitempty"`
}

type BusRoute struct {
	ID            string         `json:"id"`
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	NameEn        string         `json:"name_en"`
	From          string         `json:"from"`
	To            string         `json:"to"`
	StopCount     int            `json:"stop_count"`
	Stops         []BusRouteStop `json:"stops"`
	MetroStations []string       `json:"metro_stations"`
}

type BusRouteSummary struct {
	ID            string   `json:"id"`
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	NameEn        string   `json:"name_en"`
	From          string   `json:"from"`
	To            string   `json:"to"`
	StopCount     int      `json:"stop_count"`
	MetroStations []string `json:"metro_stations"`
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

type BusMetroConnection struct {
	Station RichStation   `json:"station"`
	Stops   []BusStopInfo `json:"stops"`
	Routes  []string      `json:"routes"`
}

type BusStopRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type BusTripLeg struct {
	RouteID   string       `json:"route_id"`
	RouteName string       `json:"route_name"`
	Stops     []BusStopRef `json:"stops"`
}

type BusTrip struct {
	From      BusStopRef   `json:"from"`
	To        BusStopRef   `json:"to"`
	Transfers int          `json:"transfers"`
	Legs      []BusTripLeg `json:"legs"`
}
