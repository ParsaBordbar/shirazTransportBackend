package handlers

import (
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetStations godoc
// @Summary      Live OSM station lookup (legacy)
// @Description  Queries the Nominatim (OpenStreetMap) API live on every call and returns matching subway stations in Shiraz. Response is a slim model with name and basic extra tags only. Prefer GET /stations/osm for the full cached dataset.
// @Tags         Legacy
// @Produce      json
// @Success      200  {array}   services.NominatimSubwayEntrance
// @Failure      502  {object}  models.APIError
// @Router       /stations [get]
func GetStations(c *fiber.Ctx) error {
	svc := services.NewStationService()
	stations, err := svc.FetchStations()
	if err != nil {
		// The failure is upstream at Nominatim, not in this service — 502 is the
		// honest status for a caller deciding whether to retry.
		return upstreamFailed(c, "nominatim lookup failed: "+err.Error())
	}
	return c.JSON(stations)
}

// GetOSMStations godoc
// @Summary      Cached OSM station list (full)
// @Description  Returns the complete Nominatim OpenStreetMap station dataset for Shiraz, served from an in-memory cache that is refreshed automatically every 7 days. Each entry includes the OSM node ID, coordinates, full address breakdown, and all extra tags (operator, network, opening_date, wheelchair, etc.). Use this instead of the legacy /stations endpoint to avoid hitting Nominatim on every request.
// @Tags         Stations
// @Produce      json
// @Success      200  {array}   services.NominatimStation
// @Failure      503  {object}  models.APIError
// @Router       /stations/osm [get]
func GetOSMStations(c *fiber.Ctx) error {
	stations := services.GetCachedStations()
	if stations == nil {
		return unavailable(c, "OSM station cache is not ready yet — please retry in a few seconds")
	}
	return c.JSON(stations)
}

// GetOSMCacheStatus godoc
// @Summary      OSM cache metadata
// @Description  Returns the current state of the Nominatim station cache: how many entries are stored, when the last fetch occurred, and how many hours ago that was.
// @Tags         Stations
// @Produce      json
// @Success      200  {object}  services.NominatimCacheStatus
// @Router       /stations/osm/status [get]
func GetOSMCacheStatus(c *fiber.Ctx) error {
	return c.JSON(services.GetOSMCacheStatus())
}
