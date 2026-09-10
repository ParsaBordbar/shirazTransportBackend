package handlers

import (
	"errors"

	"shirazMetro/internal/services"
	"shirazMetro/internal/store"

	"github.com/gofiber/fiber/v2"
)

func busError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, services.ErrBusStopUnknown), errors.Is(err, services.ErrBusUnreachable):
		return notFound(c, err.Error())
	default:
		return badRequest(c, err.Error())
	}
}

// GetBusRoutes godoc
// @Summary      List bus routes
// @Description  Every city bus route with its number, ends and stop count. Filter with `stop` — a bus stop ID (e.g. BS-042) or a stop name — to get only the routes calling there. The source publishes stop sequences only: no coordinates, no timetable.
// @Tags         Bus
// @Produce      json
// @Param        stop  query  string  false  "Bus stop ID or name — only routes calling at it"
// @Success      200  {object}  models.BusRoutesResponse
// @Failure      400  {object}  models.APIError
// @Failure      404  {object}  models.APIError
// @Router       /bus/routes [get]
func GetBusRoutes(c *fiber.Ctx) error {
	out, err := services.BusRoutesIndex(c.Query("stop"))
	if err != nil {
		return busError(c, err)
	}
	return c.JSON(out)
}

// GetBusRouteByID godoc
// @Summary      Get a bus route
// @Description  One bus route with its full ordered stop list; each call carries the `stop_id` to look up in /bus/stops. Route IDs are the route number; a number published twice for two itineraries gets a letter suffix (27, 27b).
// @Tags         Bus
// @Produce      json
// @Param        routeId  path  string  true  "Route ID (e.g. 70)"
// @Success      200  {object}  models.BusRoute
// @Failure      404  {object}  models.APIError
// @Router       /bus/routes/{routeId} [get]
func GetBusRouteByID(c *fiber.Ctx) error {
	id := c.Params("routeId")
	if r, ok := store.BusRouteByID(id); ok {
		return c.JSON(r)
	}
	return notFound(c, "bus route not found: "+id)
}

// GetBusStops godoc
// @Summary      List bus stops
// @Description  Every bus stop with the routes serving it. Spelling variants of one stop (بولوار/بلوار, ولی عصر/ولیعصر) are one record: the first published spelling is the name, the rest are aliases. Coordinates are absent until a stop has been matched to OpenStreetMap.
// @Tags         Bus
// @Produce      json
// @Param        limit  query  int  false  "Maximum results (default all)"
// @Success      200  {object}  models.BusStopsResponse
// @Router       /bus/stops [get]
func GetBusStops(c *fiber.Ctx) error {
	return c.JSON(services.SearchBusStops("", c.QueryInt("limit", 0)))
}

// SearchBusStops godoc
// @Summary      Search bus stops
// @Description  Ranked search over stop names and aliases with the same Persian folding as station search: exact spelling first, then prefix, then substring.
// @Tags         Bus
// @Produce      json
// @Param        q      query  string  true   "Search text (Persian)"
// @Param        limit  query  int     false  "Maximum results (default 10, max 100)"
// @Success      200  {object}  models.BusStopsResponse
// @Failure      400  {object}  models.APIError
// @Router       /bus/stops/search [get]
func SearchBusStops(c *fiber.Ctx) error {
	q := c.Query("q")
	if q == "" {
		return badRequest(c, "the q query parameter is required")
	}
	limit := c.QueryInt("limit", 10)
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	return c.JSON(services.SearchBusStops(q, limit))
}

// GetBusStopByID godoc
// @Summary      Get a bus stop
// @Description  One bus stop by ID (e.g. BS-042) with its aliases, the routes serving it and, if it stands at a metro station, that station's ID.
// @Tags         Bus
// @Produce      json
// @Param        stopId  path  string  true  "Bus stop ID (e.g. BS-042)"
// @Success      200  {object}  models.BusStopInfo
// @Failure      404  {object}  models.APIError
// @Router       /bus/stops/{stopId} [get]
func GetBusStopByID(c *fiber.Ctx) error {
	id := c.Params("stopId")
	if s, ok := store.BusStopByID(id); ok {
		return c.JSON(s)
	}
	return notFound(c, "bus stop not found: "+id)
}

// GetBusMetroConnections godoc
// @Summary      Bus stops at each metro station
// @Description  Every metro station with a bus stop at it, listing those stops and the route numbers calling there. Only stops verified to be at the station are linked; a bare street name is not.
// @Tags         Bus
// @Produce      json
// @Success      200  {array}  models.BusMetroConnection
// @Router       /bus/connections [get]
func GetBusMetroConnections(c *fiber.Ctx) error {
	return c.JSON(services.BusMetroConnections())
}

// GetStationBus godoc
// @Summary      Bus stops at a metro station
// @Description  The bus stops standing at this metro station and the routes calling there, so a client can hand a `stop_id` straight to /bus/trip for the last mile.
// @Tags         Stations
// @Produce      json
// @Param        stationId  path  string  true  "Station ID (e.g. L1-13)"
// @Success      200  {object}  models.BusMetroConnection
// @Failure      404  {object}  models.APIError
// @Router       /stations/{stationId}/bus [get]
func GetStationBus(c *fiber.Ctx) error {
	id := c.Params("stationId")
	out, ok := services.BusAtMetroStation(id)
	if !ok {
		return notFound(c, "station not found: "+id)
	}
	return c.JSON(out)
}

// PlanBusTrip godoc
// @Summary      Plan a bus trip
// @Description  The bus itinerary between two stops with the fewest changes, then the fewest stops: one leg per bus, each naming the route and listing the stops ridden from boarding to alighting. Each end is a bus stop ID (BS-042) or a stop name — an exact spelling or a partial that matches exactly one stop; an ambiguous name is rejected with the candidates. Routes are assumed to run both ways along their stop list. No times are quoted because none are published.
// @Tags         Bus
// @Produce      json
// @Param        from  query  string  true  "Origin bus stop: ID or name"
// @Param        to    query  string  true  "Destination bus stop: ID or name"
// @Success      200  {object}  models.BusTrip
// @Failure      400  {object}  models.APIError
// @Failure      404  {object}  models.APIError
// @Router       /bus/trip [get]
func PlanBusTrip(c *fiber.Ctx) error {
	from, to := c.Query("from"), c.Query("to")
	if from == "" || to == "" {
		return badRequest(c, "from and to query parameters are required")
	}
	trip, err := services.PlanBusTrip(from, to)
	if err != nil {
		return busError(c, err)
	}
	return c.JSON(trip)
}
