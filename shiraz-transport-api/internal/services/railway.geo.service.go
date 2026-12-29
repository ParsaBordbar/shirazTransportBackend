package services

import (
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

const railwayStroke = "#7C3AED"

var railwayStationsGeoJSON memo[models.GeoJSONFeatureCollection]

// RailwayStationsGeoJSON renders every railway station as a GeoJSON Point. The
// result is shared and must be treated as read-only.
func RailwayStationsGeoJSON() models.GeoJSONFeatureCollection {
	return railwayStationsGeoJSON.get(computeRailwayStationsGeoJSON)
}

func computeRailwayStationsGeoJSON() models.GeoJSONFeatureCollection {
	fc := models.GeoJSONFeatureCollection{
		Type:     "FeatureCollection",
		Features: []models.GeoJSONFeature{},
	}
	for _, s := range store.RailwayStations() {
		if !s.Located() {
			continue
		}
		props := map[string]any{
			"kind":         "railway_station",
			"id":           s.ID,
			"name":         s.Name,
			"name_en":      s.NameEn,
			"osm_type":     s.OSMType,
			"osm_id":       s.OSMID,
			"bus_stop_ids": s.BusStopIDs,
			"bus_routes":   s.BusRoutes,
			"marker-color": railwayStroke,
			"marker-size":  "medium",
		}
		if len(s.Aliases) > 0 {
			props["aliases"] = s.Aliases
		}
		if s.Wikidata != "" {
			props["wikidata"] = s.Wikidata
		}
		if s.Wikipedia != "" {
			props["wikipedia"] = s.Wikipedia
		}
		if s.MetroStationID != "" {
			props["metro_station_id"] = s.MetroStationID
		}
		fc.Features = append(fc.Features, models.GeoJSONFeature{
			Type:       "Feature",
			ID:         s.ID,
			Geometry:   models.GeoJSONGeometry{Type: "Point", Coordinates: [2]float64{s.Lon, s.Lat}},
			Properties: props,
		})
	}
	return fc
}
