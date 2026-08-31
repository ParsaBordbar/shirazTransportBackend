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
	LineName   string   `json:"line_name,omitempty"`
	LineColor  string   `json:"line_color,omitempty"`
	FromNameFa string   `json:"from_name_fa,omitempty"`
	ToNameFa   string   `json:"to_name_fa,omitempty"`
	Kind       string   `json:"kind,omitempty"` // "ride" or "transfer"
	Minutes    int      `json:"minutes"`
	StationIDs []string `json:"station_ids,omitempty"`
	DistanceKm float64  `json:"distance_km,omitempty"`
}

type TripPlan struct {
	Origin      string     `json:"origin"`
	Destination string     `json:"destination"`
	TotalStops  int        `json:"total_stops"`
	Transfers   int        `json:"transfers"`
	Steps       []TripStep `json:"steps"`

	// Added in v2.1 — all existing fields above are unchanged.
	OriginName      string    `json:"origin_name,omitempty"`
	DestinationName string    `json:"destination_name,omitempty"`
	TotalMinutes    int       `json:"total_minutes"`
	RideMinutes     int       `json:"ride_minutes"`
	TransferMinutes int       `json:"transfer_minutes"`
	DistanceKm      float64   `json:"distance_km"`
	LinesUsed       []string  `json:"lines_used,omitempty"`
	Path            []string  `json:"path,omitempty"`
	Fare            *TripFare `json:"fare,omitempty"`
	Accessible      bool      `json:"step_free_accessible"`
}

// TripFare is the cheapest single-journey fare that covers the planned trip.
// When no single ticket covers the route only Note is set, so every other field
// is omitempty rather than reported as an empty string or a zero price.
type TripFare struct {
	ID         string `json:"id,omitempty"`
	NameEn     string `json:"name_en,omitempty"`
	Name       string `json:"name,omitempty"`
	PriceIRR   int    `json:"price_irr,omitempty"`
	PriceToman int    `json:"price_toman,omitempty"`
	Note       string `json:"note,omitempty"`
}
