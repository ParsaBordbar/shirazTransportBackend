package handlers

import (
	"shirazMetro/internal/services"

	"github.com/gofiber/fiber/v2"
)

func GetStations(c *fiber.Ctx) error {
    svc := services.NewStationService()
    stations, err := svc.FetchStations()
    if err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }
    return c.JSON(stations)
}