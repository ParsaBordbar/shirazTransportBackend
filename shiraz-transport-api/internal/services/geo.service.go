package services

import (
	"sort"

	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

// walkingMetersPerMinute is a comfortable urban walking pace (~4.8 km/h).
const walkingMetersPerMinute = 80.0

// nearbyLimit bounds a ?limit= to the range the nearby endpoints document:
// 5 when absent, never more than 100. A too-large value is capped, not reset.
func nearbyLimit(limit int) int {
	switch {
	case limit <= 0:
		return 5
	case limit > 100:
		return 100
	}
	return limit
}

// NearbyStations returns the stations within radiusMeters of a point, nearest
// first. A radius of 0 means "no limit" and just returns the closest ones.
func NearbyStations(lat, lon float64, radiusMeters, limit int) models.NearbyResponse {
	limit = nearbyLimit(limit)

	all := store.OperationalStations()
	resp := models.NearbyResponse{
		Lat:          lat,
		Lon:          lon,
		RadiusMeters: radiusMeters,
		Stations:     make([]models.NearbyStation, 0, len(all)),
	}

	for _, s := range all {
		d := utils.HaversineMeters(lat, lon, s.Lat, s.Lon)
		if radiusMeters > 0 && d > float64(radiusMeters) {
			continue
		}
		bearing := utils.CompassBearing(lat, lon, s.Lat, s.Lon)
		resp.Stations = append(resp.Stations, models.NearbyStation{
			Station:          s,
			DistanceMeters:   int(d + 0.5),
			WalkingMinutes:   int(d/walkingMetersPerMinute + 0.5),
			BearingDegrees:   int(bearing + 0.5),
			CompassDirection: utils.CompassPoint(bearing),
		})
	}

	sort.SliceStable(resp.Stations, func(i, j int) bool {
		return resp.Stations[i].DistanceMeters < resp.Stations[j].DistanceMeters
	})
	if len(resp.Stations) > limit {
		resp.Stations = resp.Stations[:limit]
	}
	resp.Count = len(resp.Stations)
	return resp
}

// The GeoJSON payloads are pure functions of the station data, and building one
// allocates a property map per feature. Cache them per filter.
var (
	networkGeoJSON  keyedMemo[models.GeoJSONFeatureCollection]
	stationsGeoJSON keyedMemo[models.GeoJSONFeatureCollection]
)

// NetworkGeoJSON renders the network as a GeoJSON FeatureCollection: one
// LineString per line plus one Point per station. Drop it straight into
// Leaflet, Mapbox GL, OpenLayers or QGIS. lineFilter of "" means all lines.
// The result is shared and must be treated as read-only.
func NetworkGeoJSON(lineFilter string) models.GeoJSONFeatureCollection {
	return networkGeoJSON.get(lineFilter, computeNetworkGeoJSON)
}

func computeNetworkGeoJSON(lineFilter string) models.GeoJSONFeatureCollection {
	fc := models.GeoJSONFeatureCollection{
		Type:     "FeatureCollection",
		Features: []models.GeoJSONFeature{},
	}

	lineIDs := store.LineIDs()
	if lineFilter != "" {
		lineIDs = []string{lineFilter}
	}

	for _, lineID := range lineIDs {
		stations := store.StationsOnLine(lineID)
		if len(stations) == 0 {
			continue
		}

		coords := make([][2]float64, 0, len(stations))
		for _, s := range stations {
			if store.Located(s) {
				coords = append(coords, [2]float64{s.Lon, s.Lat}) // GeoJSON is lon,lat
			}
		}

		props := map[string]any{
			"line_id":  lineID,
			"kind":     "line",
			"stations": len(stations),
			"located":  len(coords),
		}
		if l, ok := store.LineByID(lineID); ok {
			props["name"] = l.Name
			props["name_en"] = l.NameEn
			props["status"] = l.Status
			props["stroke"] = l.Color // simplestyle-spec: honoured by geojson.io
			props["stroke-width"] = 4
			props["length_km"] = l.LengthKm
		}

		// A LineString needs two points; an unbuilt line with fewer located
		// stations contributes only its points.
		if len(coords) >= 2 {
			fc.Features = append(fc.Features, models.GeoJSONFeature{
				Type:       "Feature",
				ID:         lineID,
				Geometry:   models.GeoJSONGeometry{Type: "LineString", Coordinates: coords},
				Properties: props,
			})
		}

		for _, s := range stations {
			if store.Located(s) {
				fc.Features = append(fc.Features, stationFeature(s))
			}
		}
	}

	return fc
}

// StationsGeoJSON renders only the station points. The result is shared and
// must be treated as read-only.
func StationsGeoJSON(lineFilter string) models.GeoJSONFeatureCollection {
	return stationsGeoJSON.get(lineFilter, computeStationsGeoJSON)
}

func computeStationsGeoJSON(lineFilter string) models.GeoJSONFeatureCollection {
	fc := models.GeoJSONFeatureCollection{
		Type:     "FeatureCollection",
		Features: []models.GeoJSONFeature{},
	}
	for _, s := range store.AllStations() {
		if (lineFilter != "" && s.LineID != lineFilter) || !store.Located(s) {
			continue
		}
		fc.Features = append(fc.Features, stationFeature(s))
	}
	return fc
}

func stationFeature(s models.RichStation) models.GeoJSONFeature {
	props := map[string]any{
		"kind":        "station",
		"id":          s.ID,
		"line_id":     s.LineID,
		"order":       s.Order,
		"name":        s.Name,
		"name_en":     s.NameEn,
		"wheelchair":  s.Wheelchair,
		"interchange": s.Interchange,
		"status":      s.Status,
		"landmarks":   s.Landmarks,
	}
	if l, ok := store.LineByID(s.LineID); ok {
		props["marker-color"] = l.Color
	}
	return models.GeoJSONFeature{
		Type:       "Feature",
		ID:         s.ID,
		Geometry:   models.GeoJSONGeometry{Type: "Point", Coordinates: [2]float64{s.Lon, s.Lat}},
		Properties: props,
	}
}
