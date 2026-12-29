package handlers

import (
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/services"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// Version is the API build version reported by /health.
const Version = "2.1.0"

var startedAt = time.Now()

// GetHealth godoc
// @Summary      Health check
// @Description  Liveness and readiness probe. Reports uptime, how much static data is loaded, and how many OSM records are cached. Use this as the health-check path on your hosting platform.
// @Tags         Meta
// @Produce      json
// @Success      200  {object}  models.Health
// @Router       /health [get]
func GetHealth(c *fiber.Ctx) error {
	return c.JSON(models.Health{
		Status:        "ok",
		City:          configs.City.ID,
		Version:       Version,
		UptimeSeconds: int64(time.Since(startedAt).Seconds()),
		Stations:      len(store.AllStations()),
		Lines:         len(configs.MetroLines.Lines),
		OSMCached:     len(services.GetCachedStations()),
		BusRoutes:     len(store.BusRoutes()),
		BusStops:      len(store.BusStops()),
		Terminals:     len(store.Terminals()),
		RailStations:  len(store.RailwayStations()),
		History:       services.HistoryStatus(),
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
	})
}

// GetStats godoc
// @Summary      Computed network statistics
// @Description  Figures derived from the station dataset itself rather than the hand-maintained numbers in /info: station and interchange counts, wheelchair coverage, per-line end-to-end travel time, average hop time, average station spacing in metres, and the geographic bounding box of the network.
// @Tags         Network
// @Produce      json
// @Success      200  {object}  models.NetworkStats
// @Router       /stats [get]
func GetStats(c *fiber.Ctx) error {
	return c.JSON(services.NetworkStatistics())
}

// GetInterchanges godoc
// @Summary      List interchange stations
// @Description  Returns every station where a rider can change lines, paired with the stations it connects to.
// @Tags         Stations
// @Produce      json
// @Success      200  {array}  models.StationNeighbors
// @Router       /interchanges [get]
func GetInterchanges(c *fiber.Ctx) error {
	list := store.Interchanges()
	out := make([]models.StationNeighbors, 0, len(list))
	for _, s := range list {
		n, err := services.StationNeighbors(s.ID)
		if err != nil {
			continue
		}
		out = append(out, *n)
	}
	return c.JSON(out)
}

// GetNetworkGeoJSON godoc
// @Summary      Whole network as GeoJSON
// @Description  Returns a GeoJSON FeatureCollection containing one LineString per metro line plus one Point per station, with simplestyle-spec colours taken from the line metadata. Drop the response straight into Leaflet, Mapbox GL, OpenLayers, QGIS or geojson.io.
// @Tags         Geo
// @Produce      json
// @Param        line  query  string  false  "Restrict to a single line (e.g. line1)"
// @Success      200  {object}  models.GeoJSONFeatureCollection
// @Failure      400  {object}  models.APIError
// @Router       /geojson [get]
func GetNetworkGeoJSON(c *fiber.Ctx) error {
	line := c.Query("line")
	if line != "" && !knownLine(line) {
		return badRequest(c, "unknown line: "+line)
	}
	return sendNetworkGeoJSON(c, line)
}

// sendNetworkGeoJSON serves a line already known to exist, or "" for all of them.
func sendNetworkGeoJSON(c *fiber.Ctx, line string) error {
	return sendRendered(c, "geojson:"+line, func() any { return services.NetworkGeoJSON(line) })
}

// GetStationsGeoJSON godoc
// @Summary      Stations as GeoJSON points
// @Description  Returns a GeoJSON FeatureCollection of station Points only — no line geometry. Handy for marker layers and clustering.
// @Tags         Geo
// @Produce      json
// @Param        line  query  string  false  "Restrict to a single line (e.g. line1)"
// @Success      200  {object}  models.GeoJSONFeatureCollection
// @Failure      400  {object}  models.APIError
// @Router       /stations/geojson [get]
func GetStationsGeoJSON(c *fiber.Ctx) error {
	line := c.Query("line")
	if line != "" && !knownLine(line) {
		return badRequest(c, "unknown line: "+line)
	}
	return sendRendered(c, "stations-geojson:"+line, func() any { return services.StationsGeoJSON(line) })
}

// GetLineGeoJSON godoc
// @Summary      One line as GeoJSON
// @Description  Returns the GeoJSON FeatureCollection for a single line: its LineString plus its station Points.
// @Tags         Geo
// @Produce      json
// @Param        lineId  path  string  true  "Line ID (e.g. line1)"
// @Success      200  {object}  models.GeoJSONFeatureCollection
// @Failure      404  {object}  models.APIError
// @Router       /lines/{lineId}/geojson [get]
func GetLineGeoJSON(c *fiber.Ctx) error {
	lineID := c.Params("lineId")
	if !knownLine(lineID) {
		return notFound(c, "line not found: "+lineID)
	}
	return sendNetworkGeoJSON(c, lineID)
}
