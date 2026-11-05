package models

// Fare represents a single ticket/fare type.
type Fare struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	// Price is in FareList.Currency's units; it is what every calculation reads.
	Price int `json:"price"`
	// PriceIRR and PriceToman are the Iranian denominations, set only by packs that
	// price in rials. Pointers, because a free fare must still serve an explicit 0.
	PriceIRR        *int     `json:"price_irr,omitempty"`
	PriceToman      *int     `json:"price_toman,omitempty"`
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
