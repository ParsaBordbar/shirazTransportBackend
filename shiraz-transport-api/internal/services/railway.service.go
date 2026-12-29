package services

import (
	"slices"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// SearchRailwayStations lists or ranks mainline railway stations. An empty
// query returns every station in dataset order; otherwise it matches IDs, names,
// English names and aliases with Persian folding, ranked exact > prefix >
// substring.
func SearchRailwayStations(query string, limit int) models.RailwayStationsResponse {
	var stations []models.RailwayStationInfo
	if strings.TrimSpace(query) == "" {
		stations = store.RailwayStations()
	} else {
		stations = matchRailwayStations(query)
	}
	if limit > 0 && len(stations) > limit {
		stations = stations[:limit]
	}
	if stations == nil {
		stations = []models.RailwayStationInfo{}
	}
	p := configs.RailStations
	notes := p.Notes
	if notes == nil {
		notes = []string{}
	}
	return models.RailwayStationsResponse{
		Source:      p.Source,
		SourceEn:    p.SourceEn,
		LastUpdated: p.LastUpdated,
		Notes:       notes,
		Query:       query,
		Count:       len(stations),
		Stations:    stations,
	}
}

func matchRailwayStations(query string) []models.RailwayStationInfo {
	q := store.RailwayStationKey(query)
	if q == "" {
		return nil
	}
	var tiers [3][]models.RailwayStationInfo
	for i, s := range store.RailwayStations() {
		best := -1
		for _, k := range store.RailwayStationKeys(i) {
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
			tiers[best] = append(tiers[best], s)
		}
	}
	return slices.Concat(tiers[0], tiers[1], tiers[2])
}

// NearbyRailwayStations returns the railway stations closest to a point, nearest
// first, with distance, walking time at 80 m/min, bearing and compass direction.
// A radius of 0 means no limit.
func NearbyRailwayStations(lat, lon float64, radiusMeters, limit int) models.NearbyRailwayStationsResponse {
	all := store.RailwayStations()
	hits := nearest(len(all), func(i int) (float64, float64, bool) {
		return all[i].Lat, all[i].Lon, all[i].Located()
	}, lat, lon, radiusMeters, nearbyLimit(limit))

	resp := models.NearbyRailwayStationsResponse{
		Lat:          lat,
		Lon:          lon,
		RadiusMeters: radiusMeters,
		Count:        len(hits),
		Stations:     make([]models.NearbyRailwayStation, 0, len(hits)),
	}
	for _, h := range hits {
		s := all[h.index]
		bearing := utils.CompassBearing(lat, lon, s.Lat, s.Lon)
		resp.Stations = append(resp.Stations, models.NearbyRailwayStation{
			Station:          s,
			DistanceMeters:   int(h.meters + 0.5),
			WalkingMinutes:   walkMinutes(h.meters),
			BearingDegrees:   int(bearing + 0.5),
			CompassDirection: utils.CompassPoint(bearing),
		})
	}
	return resp
}
