package models

type TripStep struct {
	Line      string `json:"line"`
	From      string `json:"from"`
	FromName  string `json:"from_name"`
	To        string `json:"to"`
	ToName    string `json:"to_name"`
	Stops     int    `json:"stops"`
	Direction string `json:"direction"`

	// Added in v2.1 — all existing fields above are unchanged.
	LineName   string `json:"line_name,omitempty"`
	LineNameFa string `json:"line_name_fa,omitempty"`
	LineColor  string `json:"line_color,omitempty"`
	FromNameFa string `json:"from_name_fa,omitempty"`
	ToNameFa   string `json:"to_name_fa,omitempty"`
	// DirectionFa is Direction in Persian: the same terminus, named in Persian.
	DirectionFa string   `json:"direction_fa,omitempty"`
	Kind        string   `json:"kind,omitempty"` // "ride" or "transfer"
	Minutes     int      `json:"minutes"`
	StationIDs  []string `json:"station_ids,omitempty"`
	DistanceKm  float64  `json:"distance_km,omitempty"`
}

type TripPlan struct {
	Origin      string     `json:"origin"`
	Destination string     `json:"destination"`
	TotalStops  int        `json:"total_stops"`
	Transfers   int        `json:"transfers"`
	Steps       []TripStep `json:"steps"`

	// Added in v2.1 — all existing fields above are unchanged.
	OriginName        string    `json:"origin_name,omitempty"`
	OriginNameFa      string    `json:"origin_name_fa,omitempty"`
	DestinationName   string    `json:"destination_name,omitempty"`
	DestinationNameFa string    `json:"destination_name_fa,omitempty"`
	TotalMinutes      int       `json:"total_minutes"`
	RideMinutes       int       `json:"ride_minutes"`
	TransferMinutes   int       `json:"transfer_minutes"`
	DistanceKm        float64   `json:"distance_km"`
	LinesUsed         []string  `json:"lines_used,omitempty"`
	Path              []string  `json:"path,omitempty"`
	Fare              *TripFare `json:"fare,omitempty"`
	Accessible        bool      `json:"step_free_accessible"`
}

// TripFare is the cheapest single-journey fare that covers the planned trip.
// When no single ticket covers the route only Note is set, so every other field
// is omitempty rather than reported as an empty string or a zero price.
type TripFare struct {
	ID         string `json:"id,omitempty"`
	NameEn     string `json:"name_en,omitempty"`
	Name       string `json:"name,omitempty"`
	Price      int    `json:"price,omitempty"`
	Currency   string `json:"currency,omitempty"`
	PriceIRR   int    `json:"price_irr,omitempty"`
	PriceToman int    `json:"price_toman,omitempty"`
	Note       string `json:"note,omitempty"`
}

// --- Time-aware and door-to-door planning -----------------------------------

// WalkLeg is the on-foot portion at one end of a door-to-door journey: from the
// caller's coordinates to the boarding station, or from the alighting station
// to the destination coordinates.
type WalkLeg struct {
	FromLat          float64 `json:"from_lat"`
	FromLon          float64 `json:"from_lon"`
	ToLat            float64 `json:"to_lat"`
	ToLon            float64 `json:"to_lon"`
	StationID        string  `json:"station_id"`
	StationName      string  `json:"station_name"`
	StationNameFa    string  `json:"station_name_fa"`
	DistanceMeters   int     `json:"distance_meters"`
	Minutes          int     `json:"minutes"`
	BearingDegrees   int     `json:"bearing_degrees"`
	CompassDirection string  `json:"compass_direction"`
}

// StepTimes is one ride step placed on the clock.
type StepTimes struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Line        string `json:"line"`
	Board       string `json:"board"`
	Arrive      string `json:"arrive"`
	WaitMinutes int    `json:"wait_minutes"`
	// Timetabled is false when the leg's line publishes no timetable for the
	// service day, in which case Board is the earliest time the rider could be
	// on the platform, not a scheduled departure.
	Timetabled bool   `json:"timetabled"`
	Note       string `json:"note,omitempty"`
}

// TripSchedule places a plan on the clock: when to board, when each leg runs,
// and when the rider arrives. Waiting for the first train is real journey time
// that TotalMinutes on the plan itself does not include.
type TripSchedule struct {
	DepartAfter  string      `json:"depart_after"`
	Service      string      `json:"service"`
	BoardAt      string      `json:"board_at"`
	ArriveAt     string      `json:"arrive_at"`
	WaitMinutes  int         `json:"wait_minutes"`
	TotalMinutes int         `json:"total_minutes"`
	Steps        []StepTimes `json:"steps"`
	// Timetabled is false when any leg ran on an untimetabled line, so the
	// times are a lower bound rather than a schedule.
	Timetabled bool   `json:"timetabled"`
	Note       string `json:"note,omitempty"`
	// Day is the service day the times were resolved against.
	Day *ServiceDay `json:"day,omitempty"`
}

// TripResponse is what /trip returns. It embeds the cached TripPlan, so every
// field the endpoint has always returned stays at the top level, and adds the
// walking legs and clock times only when the caller asked for them.
type TripResponse struct {
	TripPlan
	WheelchairRoute   bool          `json:"wheelchair_route,omitempty"`
	WalkToOrigin      *WalkLeg      `json:"walk_to_origin,omitempty"`
	WalkFromDest      *WalkLeg      `json:"walk_from_destination,omitempty"`
	WalkMinutes       int           `json:"walk_minutes,omitempty"`
	DoorToDoorMinutes int           `json:"door_to_door_minutes,omitempty"`
	Schedule          *TripSchedule `json:"schedule,omitempty"`
	Note              string        `json:"note,omitempty"`
}
