package handlers

import (
	"shiraztransport/internal/services"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// GetRailwayStations godoc
// @Summary      List railway stations
// @Description  Every mainline passenger railway station in the city pack (e.g. ایستگاه راه‌آهن شیراز, RS-01), with aliases, coordinates, the OpenStreetMap feature they were taken from, the metro station linked to it, the city bus stops standing there and the bus routes calling at those stops. `?limit=` caps the list. Metro and light-rail stations are under /stations.
// @Tags         Railway
// @Produce      json
// @Param        limit  query  int  false  "Maximum results (default all)"
// @Success      200  {object}  models.RailwayStationsResponse
// @Router       /rail/stations [get]
func GetRailwayStations(c *fiber.Ctx) error {
	limit := c.QueryInt("limit", 0)
	if limit <= 0 {
		return sendRendered(c, "rail-stations", func() any { return services.SearchRailwayStations("", 0) })
	}
	return c.JSON(services.SearchRailwayStations("", limit))
}

// SearchRailwayStations godoc
// @Summary      Search railway stations
// @Description  Ranked search over railway station IDs, names, English names and aliases with Persian folding: exact spelling first, then prefix, then substring. "راه‌آهن", "راه آهن" and "ایستگاه قطار" all match the Shiraz station.
// @Tags         Railway
// @Produce      json
// @Param        q      query  string  true   "Search text (Persian or English)"
// @Param        limit  query  int     false  "Maximum results (default 10, max 100)"
// @Success      200  {object}  models.RailwayStationsResponse
// @Failure      400  {object}  models.APIError
// @Router       /rail/stations/search [get]
func SearchRailwayStations(c *fiber.Ctx) error {
	q := c.Query("q")
	if q == "" {
		return badRequest(c, "the q query parameter is required")
	}
	limit := c.QueryInt("limit", 10)
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	return c.JSON(services.SearchRailwayStations(q, limit))
}

// NearbyRailwayStations godoc
// @Summary      Find railway stations near a point
// @Description  The mainline railway stations closest to a latitude/longitude, nearest first, with great-circle distance, walking time at 80 m/min, bearing and compass direction.
// @Tags         Railway
// @Produce      json
// @Param        lat     query  number  true   "Latitude (WGS84)"
// @Param        lon     query  number  true   "Longitude (WGS84)"
// @Param        radius  query  int     false  "Search radius in metres (0 = unlimited)"
// @Param        limit   query  int     false  "Maximum results (default 5, max 100)"
// @Success      200  {object}  models.NearbyRailwayStationsResponse
// @Failure      400  {object}  models.APIError
// @Router       /rail/stations/nearby [get]
func NearbyRailwayStations(c *fiber.Ctx) error {
	lat, lon, radius, err := nearbyQuery(c)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(services.NearbyRailwayStations(lat, lon, radius, c.QueryInt("limit", 5)))
}

// GetRailwayStationByID godoc
// @Summary      Get a railway station by ID
// @Description  One mainline railway station by ID (e.g. RS-01), with aliases, coordinates, its metro station link, city bus stops and bus routes.
// @Tags         Railway
// @Produce      json
// @Param        stationId  path      string  true  "Railway station ID (e.g. RS-01)"
// @Success      200        {object}  models.RailwayStationInfo
// @Failure      404        {object}  models.APIError
// @Router       /rail/stations/{stationId} [get]
func GetRailwayStationByID(c *fiber.Ctx) error {
	id := c.Params("stationId")
	if s, ok := store.RailwayStationByID(id); ok {
		return c.JSON(s)
	}
	return notFound(c, "railway station not found: "+id)
}

// GetRailwayStationsGeoJSON godoc
// @Summary      Railway stations as GeoJSON points
// @Description  Every mainline railway station as a GeoJSON Point with simplestyle `marker-color`, its aliases, OpenStreetMap and encyclopedia references, its metro station link and the city bus routes serving it.
// @Tags         Railway
// @Produce      json
// @Success      200  {object}  models.GeoJSONFeatureCollection
// @Router       /rail/stations/geojson [get]
func GetRailwayStationsGeoJSON(c *fiber.Ctx) error {
	return sendRendered(c, "rail-stations-geojson", func() any { return services.RailwayStationsGeoJSON() })
}
