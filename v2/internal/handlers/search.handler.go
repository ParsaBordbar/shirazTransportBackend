package handlers

import (
	"strconv"

	"shirazMetro/internal/services"

	"github.com/gofiber/fiber/v2"
)

// SearchStations godoc
// @Summary      Search stations
// @Description  Free-text search across station names (Persian and English), landmarks, neighbourhoods and street access points. Persian/Arabic character variants (ی/ي, ک/ك) and diacritics are folded, so "زنديه" and "زندیه" both match. Results are ranked: exact name > prefix > word prefix > substring, with name matches outranking landmark matches.
// @Tags         Stations
// @Produce      json
// @Param        q      query  string  true   "Search text, Persian or English"
// @Param        line   query  string  false  "Restrict to a line (line1, line2)"
// @Param        limit  query  int     false  "Maximum results (default 10, max 100)"
// @Success      200  {object}  models.SearchResponse
// @Failure      400  {object}  models.APIError
// @Router       /stations/search [get]
func SearchStations(c *fiber.Ctx) error {
	q := c.Query("q")
	if q == "" {
		return badRequest(c, "the q query parameter is required")
	}
	line := c.Query("line")
	if line != "" && !knownLine(line) {
		return badRequest(c, "unknown line: "+line)
	}
	return c.JSON(services.SearchStations(q, line, c.QueryInt("limit", 10)))
}

// NearbyStations godoc
// @Summary      Find stations near a point
// @Description  Returns the metro stations closest to a latitude/longitude, sorted nearest first, with great-circle distance, an estimated walking time at 80 m/min, and the compass bearing from the query point.
// @Tags         Stations
// @Produce      json
// @Param        lat     query  number  true   "Latitude (WGS84)"
// @Param        lon     query  number  true   "Longitude (WGS84)"
// @Param        radius  query  int     false  "Search radius in metres (0 = unlimited)"
// @Param        limit   query  int     false  "Maximum results (default 5, max 100)"
// @Success      200  {object}  models.NearbyResponse
// @Failure      400  {object}  models.APIError
// @Router       /stations/nearby [get]
func NearbyStations(c *fiber.Ctx) error {
	latStr, lonStr := c.Query("lat"), c.Query("lon")
	if latStr == "" || lonStr == "" {
		return badRequest(c, "lat and lon query parameters are required")
	}

	lat, err := strconv.ParseFloat(latStr, 64)
	if err != nil {
		return badRequest(c, "lat must be a number")
	}
	lon, err := strconv.ParseFloat(lonStr, 64)
	if err != nil {
		return badRequest(c, "lon must be a number")
	}
	if lat < -90 || lat > 90 {
		return badRequest(c, "lat must be between -90 and 90")
	}
	if lon < -180 || lon > 180 {
		return badRequest(c, "lon must be between -180 and 180")
	}

	radius := c.QueryInt("radius", 0)
	if radius < 0 {
		return badRequest(c, "radius must not be negative")
	}

	return c.JSON(services.NearbyStations(lat, lon, radius, c.QueryInt("limit", 5)))
}

// GetStationNeighbors godoc
// @Summary      Neighbouring stations
// @Description  Returns the stations directly reachable from the given station — the previous and next stop on its own line, plus any interchange partners on other lines — and whether the station is a terminus.
// @Tags         Stations
// @Produce      json
// @Param        stationId  path  string  true  "Station ID (e.g. L1-11)"
// @Success      200  {object}  models.StationNeighbors
// @Failure      404  {object}  models.APIError
// @Router       /stations/{stationId}/neighbors [get]
func GetStationNeighbors(c *fiber.Ctx) error {
	out, err := services.StationNeighbors(c.Params("stationId"))
	if err != nil {
		return notFound(c, err.Error())
	}
	return c.JSON(out)
}
