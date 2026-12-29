package routes

import (
	"shiraztransport/internal/handlers"

	"github.com/gofiber/fiber/v2"
)

// Register wires every route. Ordering matters inside the /stations group:
// Fiber matches in registration order, so every literal path must be declared
// before the /stations/:stationId wildcard or the wildcard would swallow them.
func Register(app *fiber.App) {
	api := app.Group("/api/v2")

	// --- Meta -------------------------------------------------------------
	api.Get("/health", handlers.GetHealth)
	api.Get("/info", handlers.GetNetworkInfo)
	api.Get("/stats", handlers.GetStats)

	// --- Lines ------------------------------------------------------------
	api.Get("/lines", handlers.GetLines)
	api.Get("/lines/:lineId", handlers.GetLineByID)
	api.Get("/lines/:lineId/stations", handlers.GetLineStations)
	api.Get("/lines/:lineId/schedule", handlers.GetLineSchedule)
	api.Get("/lines/:lineId/geojson", handlers.GetLineGeoJSON)

	// --- Stations ---------------------------------------------------------
	api.Get("/stations/all", handlers.GetAllStationsRich)
	api.Get("/stations/search", handlers.SearchStations)
	api.Get("/stations/nearby", handlers.NearbyStations)
	api.Get("/stations/geojson", handlers.GetStationsGeoJSON)
	api.Get("/stations/osm/status", handlers.GetOSMCacheStatus)
	api.Get("/stations/osm", handlers.GetOSMStations)
	api.Get("/stations/:stationId/neighbors", handlers.GetStationNeighbors)
	api.Get("/stations/:stationId/bus", handlers.GetStationBus)
	api.Get("/stations/:stationId", handlers.GetStationByID)
	api.Get("/interchanges", handlers.GetInterchanges)

	// --- Fares ------------------------------------------------------------
	api.Get("/fares", handlers.GetFares)
	api.Get("/fares/:fareId", handlers.GetFareByID)

	// --- Trip planning ----------------------------------------------------
	api.Get("/trip", handlers.PlanTrip)

	// --- Bus --------------------------------------------------------------
	api.Get("/bus/routes", handlers.GetBusRoutes)
	api.Get("/bus/routes/:routeId", handlers.GetBusRouteByID)
	api.Get("/bus/routes/:routeId/geojson", handlers.GetBusRouteGeoJSON)
	api.Get("/bus/stops", handlers.GetBusStops)
	api.Get("/bus/stops/search", handlers.SearchBusStops)
	api.Get("/bus/stops/nearby", handlers.NearbyBusStops) // literal paths before :stopId
	api.Get("/bus/stops/:stopId", handlers.GetBusStopByID)
	api.Get("/bus/geojson", handlers.GetBusGeoJSON)
	api.Get("/bus/connections", handlers.GetBusMetroConnections)
	api.Get("/bus/trip", handlers.PlanBusTrip)

	// --- Intercity terminals ---------------------------------------------
	api.Get("/terminals", handlers.GetTerminals)
	api.Get("/terminals/search", handlers.SearchTerminals)
	api.Get("/terminals/nearby", handlers.NearbyTerminals)
	api.Get("/terminals/geojson", handlers.GetTerminalsGeoJSON)
	api.Get("/terminals/:terminalId", handlers.GetTerminalByID)

	// --- Railway ----------------------------------------------------------
	api.Get("/rail/stations", handlers.GetRailwayStations)
	api.Get("/rail/stations/search", handlers.SearchRailwayStations)
	api.Get("/rail/stations/nearby", handlers.NearbyRailwayStations)
	api.Get("/rail/stations/geojson", handlers.GetRailwayStationsGeoJSON)
	api.Get("/rail/stations/:stationId", handlers.GetRailwayStationByID)

	// Route history: the only writes.
	api.Use("/history", handlers.HistoryNoStore)
	api.Post("/history/token", handlers.MintHistoryToken)
	api.Get("/history/frequent", handlers.GetFrequentHistory)
	api.Get("/history", handlers.GetHistory)
	api.Post("/history", handlers.RecordHistory)
	api.Delete("/history", handlers.ClearHistory)

	api.Get("/calendar/today", handlers.GetToday)
	api.Get("/calendar/month", handlers.GetCalendarMonth)
	api.Get("/calendar/year", handlers.GetCalendarYear)
	api.Get("/calendar/holidays", handlers.GetHolidays)
	api.Get("/calendar/service", handlers.GetServiceDay)
	api.Get("/calendar/status", handlers.GetCalendarStatus)

	// --- Schedules --------------------------------------------------------
	api.Get("/schedules/calculate", handlers.CalculateSchedule)
	api.Get("/schedules/next", handlers.GetNextTrains)
	api.Get("/schedules", handlers.GetMetroSchedule)

	// --- Geo --------------------------------------------------------------
	api.Get("/geojson", handlers.GetNetworkGeoJSON)
	api.Get("/gtfs.zip", handlers.GetGTFSFeed)

	// --- OpenStreetMap (Overpass) ----------------------------------------
	api.Get("/osm/overpass/stations", handlers.GetOverpassStations)
	api.Get("/osm/overpass/lines", handlers.GetOverpassLines)
	api.Get("/osm/overpass/entrances", handlers.GetOverpassEntrances)
	api.Get("/osm/overpass/amenities", handlers.GetOverpassAmenities)

	// --- Legacy (kept for backwards compatibility) ------------------------
	api.Get("/stations", handlers.GetStations)
}
