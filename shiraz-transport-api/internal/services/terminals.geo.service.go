package services

import (
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

const terminalStroke = "#0EA5E9"

var terminalsGeoJSON memo[models.GeoJSONFeatureCollection]

// TerminalsGeoJSON renders every terminal as a GeoJSON Point. The result is
// shared and must be treated as read-only.
func TerminalsGeoJSON() models.GeoJSONFeatureCollection {
	return terminalsGeoJSON.get(computeTerminalsGeoJSON)
}

func computeTerminalsGeoJSON() models.GeoJSONFeatureCollection {
	fc := models.GeoJSONFeatureCollection{
		Type:     "FeatureCollection",
		Features: []models.GeoJSONFeature{},
	}
	for _, t := range store.Terminals() {
		if !t.Located() {
			continue
		}
		props := map[string]any{
			"kind":         "terminal",
			"id":           t.ID,
			"name":         t.Name,
			"name_en":      t.NameEn,
			"osm_type":     t.OSMType,
			"osm_id":       t.OSMID,
			"bus_stop_ids": t.BusStopIDs,
			"bus_routes":   t.BusRoutes,
			"marker-color": terminalStroke,
			"marker-size":  "medium",
		}
		if len(t.Aliases) > 0 {
			props["aliases"] = t.Aliases
		}
		fc.Features = append(fc.Features, models.GeoJSONFeature{
			Type:       "Feature",
			ID:         t.ID,
			Geometry:   models.GeoJSONGeometry{Type: "Point", Coordinates: [2]float64{t.Lon, t.Lat}},
			Properties: props,
		})
	}
	return fc
}
