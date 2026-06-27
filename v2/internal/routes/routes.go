package routes

import (
	"shirazMetro/internal/handlers"

	"github.com/gofiber/fiber/v2"
)

func Register(app *fiber.App) {

	api := app.Group("/api/v2")
	api.Get("/info", handlers.GetNetworkInfo)
	api.Get("/lines", handlers.GetLines)
	api.Get("/lines/:lineId", handlers.GetLineByID)
	api.Get("/lines/:lineId/stations", handlers.GetLineStations)
	api.Get("/lines/:lineId/schedule", handlers.GetLineSchedule)
	api.Get("/stations/all", handlers.GetAllStationsRich)
	api.Get("/stations/osm/status", handlers.GetOSMCacheStatus)
	api.Get("/stations/osm", handlers.GetOSMStations)
	api.Get("/stations/:stationId", handlers.GetStationByID)
	api.Get("/fares", handlers.GetFares)
	api.Get("/trip", handlers.PlanTrip)
	api.Get("/schedules/calculate", handlers.CalculateSchedule)
	api.Get("/schedules", handlers.GetMetroSchedule)
	api.Get("/stations", handlers.GetStations)
}
