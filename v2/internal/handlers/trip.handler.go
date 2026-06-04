package handlers

import (
	"shirazMetro/internal/services"

	"github.com/gofiber/fiber/v2"
)

// PlanTrip godoc
// @Summary      Plan a trip between two stations
// @Description  Returns the shortest route between an origin and destination station, broken into steps per line. Each step includes the line, direction of travel, boarding and alighting station, and number of stops.
// @Tags         Trip
// @Produce      json
// @Param        origin  query  string  true  "Origin station ID (e.g. L1-01)"
// @Param        dest    query  string  true  "Destination station ID (e.g. L2-05)"
// @Success      200  {object}  models.TripPlan
// @Failure      400  {object}  map[string]string
// @Router       /trip [get]
func PlanTrip(c *fiber.Ctx) error {
	origin := c.Query("origin")
	dest := c.Query("dest")
	if origin == "" || dest == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "origin and dest query parameters are required",
		})
	}

	plan, err := services.PlanTrip(origin, dest)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(plan)
}
	