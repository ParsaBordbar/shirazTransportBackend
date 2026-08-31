package models

type NetworkAccessibility struct {
	Wheelchair         bool `json:"wheelchair"`
	AudioAnnouncements bool `json:"audio_announcements"`
	BrailleSignage     bool `json:"braille_signage"`
	PrioritySitting    bool `json:"priority_seating"`
	TactilePaving      bool `json:"tactile_paving"`
}

type NetworkSocial struct {
	Instagram string `json:"instagram"`
	Telegram  string `json:"telegram"`
}

type NetworkCoordinates struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type NetworkBoundingBox struct {
	MinLat float64 `json:"min_lat"`
	MaxLat float64 `json:"max_lat"`
	MinLon float64 `json:"min_lon"`
	MaxLon float64 `json:"max_lon"`
}

type NetworkInfo struct {
	Name                   string               `json:"name"`
	NameEn                 string               `json:"name_en"`
	City                   string               `json:"city"`
	CityEn                 string               `json:"city_en"`
	Country                string               `json:"country"`
	CountryEn              string               `json:"country_en"`
	Operator               string               `json:"operator"`
	OperatorEn             string               `json:"operator_en"`
	EstablishedYear        int                  `json:"established_year"`
	TotalLines             int                  `json:"total_lines"`
	OperationalLines       int                  `json:"operational_lines"`
	TotalStations          int                  `json:"total_stations"`
	OperationalStations    int                  `json:"operational_stations"`
	TotalLengthKm          float64              `json:"total_length_km"`
	OperationalLengthKm    float64              `json:"operational_length_km"`
	AnnualRidershipMillion float64              `json:"annual_ridership_million"`
	Website                string               `json:"website"`
	Phone                  string               `json:"phone"`
	Email                  string               `json:"email"`
	Social                 NetworkSocial        `json:"social"`
	LostAndFoundPhone      string               `json:"lost_and_found_phone"`
	EmergencyPhone         string               `json:"emergency_phone"`
	Accessibility          NetworkAccessibility `json:"accessibility"`
	PaymentMethods         []string             `json:"payment_methods"`
	LanguagesSupported     []string             `json:"languages_supported"`
	Timezone               string               `json:"timezone"`
	Coordinates            NetworkCoordinates   `json:"coordinates"`
	BoundingBox            NetworkBoundingBox   `json:"bounding_box"`
}

// NetworkInfoWrapper is the root wrapper for networkInfo.json.
type NetworkInfoWrapper struct {
	Network NetworkInfo `json:"network"`
}
