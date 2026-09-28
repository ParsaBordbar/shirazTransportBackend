package models

// Fare represents a single ticket/fare type.
type Fare struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	NameEn          string   `json:"name_en"`
	PriceIRR        int      `json:"price_irr"`
	PriceToman      int      `json:"price_toman"`
	Description     string   `json:"description"`
	DescriptionEn   string   `json:"description_en"`
	ValidForLines   []string `json:"valid_for_lines"`
	TransferAllowed bool     `json:"transfer_allowed"`
	RequiresID      bool     `json:"requires_id,omitempty"`
	// Trips is set on products that carry a fixed number of journeys; Period on
	// products valid for a span of time regardless of how many. Either one means
	// the price is not the cost of one journey, so neither the trip planner's
	// "cheapest covering fare" nor the GTFS fare table may quote it per ride.
	Trips  *int   `json:"trips,omitempty"`
	Period string `json:"period,omitempty"`
}

// FareList is the root wrapper for fares.json.
type FareList struct {
	Currency        string `json:"currency"`
	CurrencyDisplay string `json:"currency_display"`
	LastUpdated     string `json:"last_updated"`
	Fares           []Fare `json:"fares"`
}
