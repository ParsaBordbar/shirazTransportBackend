package routes

import (
	"shirazMetro/internal/handlers"

	"github.com/gofiber/fiber/v2"
)

func Register(app *fiber.App) {

	api := app.Group("/api/v2")

	// api.Get("/stations", )
	api.Get("/schedules", handlers.GetMetroSchedule)
	api.Get("/stations", handlers.GetStations)
}