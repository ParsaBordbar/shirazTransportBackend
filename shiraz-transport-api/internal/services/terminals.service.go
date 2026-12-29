package services

import (
	"slices"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// SearchTerminals lists or ranks intercity terminals. An empty query returns
// every terminal in dataset order; otherwise it matches IDs, names, English
// names and aliases with Persian folding, ranked exact > prefix > substring.
func SearchTerminals(query string, limit int) models.TerminalsResponse {
	var terminals []models.TerminalInfo
	if strings.TrimSpace(query) == "" {
		terminals = store.Terminals()
	} else {
		terminals = matchTerminals(query)
	}
	if limit > 0 && len(terminals) > limit {
		terminals = terminals[:limit]
	}
	if terminals == nil {
		terminals = []models.TerminalInfo{}
	}
	p := configs.Terminals
	notes := p.Notes
	if notes == nil {
		notes = []string{}
	}
	return models.TerminalsResponse{
		Source:      p.Source,
		SourceEn:    p.SourceEn,
		LastUpdated: p.LastUpdated,
		Notes:       notes,
		Query:       query,
		Count:       len(terminals),
		Terminals:   terminals,
	}
}

func matchTerminals(query string) []models.TerminalInfo {
	q := store.TerminalKey(query)
	if q == "" {
		return nil
	}
	var tiers [3][]models.TerminalInfo
	for i, t := range store.Terminals() {
		best := -1
		for _, k := range store.TerminalKeys(i) {
			tier := -1
			switch {
			case k == q:
				tier = 0
			case strings.HasPrefix(k, q):
				tier = 1
			case strings.Contains(k, q):
				tier = 2
			}
			if tier >= 0 && (best < 0 || tier < best) {
				best = tier
			}
		}
		if best >= 0 {
			tiers[best] = append(tiers[best], t)
		}
	}
	return slices.Concat(tiers[0], tiers[1], tiers[2])
}

// NearbyTerminals returns the terminals closest to a point, nearest first, with
// distance, walking time at 80 m/min, bearing and compass direction. A radius
// of 0 means no limit.
func NearbyTerminals(lat, lon float64, radiusMeters, limit int) models.NearbyTerminalsResponse {
	all := store.Terminals()
	hits := nearest(len(all), func(i int) (float64, float64, bool) {
		return all[i].Lat, all[i].Lon, all[i].Located()
	}, lat, lon, radiusMeters, nearbyLimit(limit))

	resp := models.NearbyTerminalsResponse{
		Lat:          lat,
		Lon:          lon,
		RadiusMeters: radiusMeters,
		Count:        len(hits),
		Terminals:    make([]models.NearbyTerminal, 0, len(hits)),
	}
	for _, h := range hits {
		t := all[h.index]
		bearing := utils.CompassBearing(lat, lon, t.Lat, t.Lon)
		resp.Terminals = append(resp.Terminals, models.NearbyTerminal{
			Terminal:         t,
			DistanceMeters:   int(h.meters + 0.5),
			WalkingMinutes:   walkMinutes(h.meters),
			BearingDegrees:   int(bearing + 0.5),
			CompassDirection: utils.CompassPoint(bearing),
		})
	}
	return resp
}
