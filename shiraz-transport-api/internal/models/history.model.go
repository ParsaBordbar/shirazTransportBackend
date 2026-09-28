package models

type HistoryToken struct {
	Token          string `json:"token"`
	Header         string `json:"header"`
	MaxEntries     int    `json:"max_entries"`
	IdleExpiryDays int    `json:"idle_expiry_days"`
}

type HistoryInput struct {
	Mode       string `json:"mode"`
	Origin     string `json:"origin"`
	Dest       string `json:"dest"`
	Wheelchair bool   `json:"wheelchair,omitempty"`
}

type HistoryPlace struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	NameEn string `json:"name_en,omitempty"`
}

type HistoryEntry struct {
	Mode       string       `json:"mode"`
	Origin     HistoryPlace `json:"origin"`
	Dest       HistoryPlace `json:"dest"`
	Wheelchair bool         `json:"wheelchair,omitempty"`
	At         string       `json:"at"`
}

type HistoryResponse struct {
	Count   int            `json:"count"`
	Entries []HistoryEntry `json:"entries"`
}

type FrequentRoute struct {
	HistoryEntry
	Times int `json:"times"`
}

type FrequentRoutesResponse struct {
	Count  int             `json:"count"`
	Routes []FrequentRoute `json:"routes"`
}
