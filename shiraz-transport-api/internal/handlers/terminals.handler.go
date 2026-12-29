package handlers

import (
	"shiraztransport/internal/services"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// GetTerminals godoc
// @Summary      List intercity passenger terminals
// @Description  Every intercity terminal in the city pack (e.g. پایانه مدرس and پایانه کاراندیش in Shiraz), with aliases, coordinates, the OpenStreetMap feature they were taken from, the city bus stops standing there and the bus routes calling at those stops. `?limit=` caps the list.
// @Tags         Terminals
// @Produce      json
// @Param        limit  query  int  false  "Maximum results (default all)"
// @Success      200  {object}  models.TerminalsResponse
// @Router       /terminals [get]
func GetTerminals(c *fiber.Ctx) error {
	limit := c.QueryInt("limit", 0)
	if limit <= 0 {
		return sendRendered(c, "terminals", func() any { return services.SearchTerminals("", 0) })
	}
	return c.JSON(services.SearchTerminals("", limit))
}

// SearchTerminals godoc
// @Summary      Search intercity terminals
// @Description  Ranked search over terminal IDs, names, English names and aliases with Persian folding: exact spelling first, then prefix, then substring. "ترمینال" and "پایانه" are both accepted because the aliases carry both.
// @Tags         Terminals
// @Produce      json
// @Param        q      query  string  true   "Search text (Persian or English)"
// @Param        limit  query  int     false  "Maximum results (default 10, max 100)"
// @Success      200  {object}  models.TerminalsResponse
// @Failure      400  {object}  models.APIError
// @Router       /terminals/search [get]
func SearchTerminals(c *fiber.Ctx) error {
	q := c.Query("q")
	if q == "" {
		return badRequest(c, "the q query parameter is required")
	}
	limit := c.QueryInt("limit", 10)
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	return c.JSON(services.SearchTerminals(q, limit))
}

// NearbyTerminals godoc
// @Summary      Find terminals near a point
// @Description  The intercity terminals closest to a latitude/longitude, nearest first, with great-circle distance, walking time at 80 m/min, bearing and compass direction.
// @Tags         Terminals
// @Produce      json
// @Param        lat     query  number  true   "Latitude (WGS84)"
// @Param        lon     query  number  true   "Longitude (WGS84)"
// @Param        radius  query  int     false  "Search radius in metres (0 = unlimited)"
// @Param        limit   query  int     false  "Maximum results (default 5, max 100)"
// @Success      200  {object}  models.NearbyTerminalsResponse
// @Failure      400  {object}  models.APIError
// @Router       /terminals/nearby [get]
func NearbyTerminals(c *fiber.Ctx) error {
	lat, lon, radius, err := nearbyQuery(c)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(services.NearbyTerminals(lat, lon, radius, c.QueryInt("limit", 5)))
}

// GetTerminalByID godoc
// @Summary      Get a terminal by ID
// @Description  One intercity terminal by ID (e.g. TM-01), with aliases, coordinates, city bus stops and bus routes.
// @Tags         Terminals
// @Produce      json
// @Param        terminalId  path      string  true  "Terminal ID (e.g. TM-01)"
// @Success      200         {object}  models.TerminalInfo
// @Failure      404         {object}  models.APIError
// @Router       /terminals/{terminalId} [get]
func GetTerminalByID(c *fiber.Ctx) error {
	id := c.Params("terminalId")
	if t, ok := store.TerminalByID(id); ok {
		return c.JSON(t)
	}
	return notFound(c, "terminal not found: "+id)
}

// GetTerminalsGeoJSON godoc
// @Summary      Terminals as GeoJSON points
// @Description  Every terminal as a GeoJSON Point with simplestyle `marker-color`, its aliases, OpenStreetMap reference and the city bus routes serving it.
// @Tags         Terminals
// @Produce      json
// @Success      200  {object}  models.GeoJSONFeatureCollection
// @Router       /terminals/geojson [get]
func GetTerminalsGeoJSON(c *fiber.Ctx) error {
	return sendRendered(c, "terminals-geojson", func() any { return services.TerminalsGeoJSON() })
}
