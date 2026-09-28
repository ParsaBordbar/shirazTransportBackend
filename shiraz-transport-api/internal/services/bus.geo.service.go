package services

import (
	"sort"

	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
	"shiraztransport/internal/utils"
)

const busStroke = "#F97316"

func NearbyBusStops(lat, lon float64, radiusMeters, limit int) models.BusNearbyResponse {
	limit = nearbyLimit(limit)
	resp := models.BusNearbyResponse{
		Lat:          lat,
		Lon:          lon,
		RadiusMeters: radiusMeters,
		Stops:        []models.BusNearbyStop{},
	}
	for _, s := range store.BusStops() {
		if !s.Located() {
			continue
		}
		d := utils.HaversineMeters(lat, lon, s.Lat, s.Lon)
		if radiusMeters > 0 && d > float64(radiusMeters) {
			continue
		}
		bearing := utils.CompassBearing(lat, lon, s.Lat, s.Lon)
		resp.Stops = append(resp.Stops, models.BusNearbyStop{
			Stop:             s,
			DistanceMeters:   int(d + 0.5),
			WalkingMinutes:   int(d/walkingMetersPerMinute + 0.5),
			BearingDegrees:   int(bearing + 0.5),
			CompassDirection: utils.CompassPoint(bearing),
		})
	}
	sort.SliceStable(resp.Stops, func(i, j int) bool {
		return resp.Stops[i].DistanceMeters < resp.Stops[j].DistanceMeters
	})
	if len(resp.Stops) > limit {
		resp.Stops = resp.Stops[:limit]
	}
	resp.Count = len(resp.Stops)
	return resp
}

var busGeoJSON keyedMemo[models.GeoJSONFeatureCollection]

func BusGeoJSON(routeID string) models.GeoJSONFeatureCollection {
	return busGeoJSON.get(routeID, computeBusGeoJSON)
}

func computeBusGeoJSON(routeID string) models.GeoJSONFeatureCollection {
	fc := models.GeoJSONFeatureCollection{Type: "FeatureCollection", Features: []models.GeoJSONFeature{}}

	routes := store.BusRoutes()
	if routeID != "" {
		r, ok := store.BusRouteByID(routeID)
		if !ok {
			return fc
		}
		routes = []models.BusRoute{r}
	}

	stopIDs := map[string]bool{}
	for _, r := range routes {
		for _, sh := range store.BusShapes(r.ID) {
			geom := models.GeoJSONGeometry{Type: "MultiLineString", Coordinates: sh.Parts}
			if len(sh.Parts) == 1 {
				geom = models.GeoJSONGeometry{Type: "LineString", Coordinates: sh.Parts[0]}
			}
			fc.Features = append(fc.Features, models.GeoJSONFeature{
				Type:     "Feature",
				ID:       r.ID + ":" + sh.Direction,
				Geometry: geom,
				Properties: map[string]any{
					"kind":            "bus_route",
					"route_id":        r.ID,
					"code":            r.Code,
					"name":            r.Name,
					"name_en":         r.NameEn,
					"direction":       sh.Direction,
					"from":            sh.From,
					"to":              sh.To,
					"length_km":       sh.LengthKm,
					"parts":           len(sh.Parts),
					"source":          r.Source,
					"osm_relation_id": sh.OSMRelationID,
					"stroke":          busStroke,
					"stroke-width":    3,
				},
			})
		}
		for _, id := range store.BusRouteStopIDs(r.ID) {
			stopIDs[id] = true
		}
	}

	for _, s := range store.BusStops() {
		if !s.Located() || (routeID != "" && !stopIDs[s.ID]) {
			continue
		}
		fc.Features = append(fc.Features, busStopFeature(s))
	}
	return fc
}

func busStopFeature(s models.BusStopInfo) models.GeoJSONFeature {
	props := map[string]any{
		"kind":         "bus_stop",
		"id":           s.ID,
		"name":         s.Name,
		"routes":       s.Routes,
		"coord_match":  s.CoordMatch,
		"marker-color": busStroke,
		"marker-size":  "small",
	}
	if s.OSMNodeID != 0 {
		props["osm_node_id"] = s.OSMNodeID
	}
	if s.MetroStationID != "" {
		props["metro_station_id"] = s.MetroStationID
	}
	return models.GeoJSONFeature{
		Type:       "Feature",
		ID:         s.ID,
		Geometry:   models.GeoJSONGeometry{Type: "Point", Coordinates: [2]float64{s.Lon, s.Lat}},
		Properties: props,
	}
}

func legDistanceKm(stops []models.BusStopRef) float64 {
	var m float64
	for i := 1; i < len(stops); i++ {
		a, b := stops[i-1], stops[i]
		if (a.Lat == 0 && a.Lon == 0) || (b.Lat == 0 && b.Lon == 0) {
			return 0
		}
		m += utils.HaversineMeters(a.Lat, a.Lon, b.Lat, b.Lon)
	}
	return float64(int(m/10+0.5)) / 100
}
