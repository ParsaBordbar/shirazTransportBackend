package models

type TripStep struct {
	Line        string `json:"line"`
	From        string `json:"from"`
	FromName    string `json:"from_name"`
	To          string `json:"to"`
	ToName      string `json:"to_name"`
	Stops       int    `json:"stops"`
	Direction   string `json:"direction"`
}

type TripPlan struct {
	Origin      string     `json:"origin"`
	Destination string     `json:"destination"`
	TotalStops  int        `json:"total_stops"`
	Transfers   int        `json:"transfers"`
	Steps       []TripStep `json:"steps"`
}
