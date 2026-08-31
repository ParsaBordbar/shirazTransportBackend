package handlers

import (
	"shirazMetro/internal/services"

	"github.com/gofiber/fiber/v2"
)

// PlanTrip godoc
// @Summary      Plan a trip between two stations
// @Description  Returns the fastest route between an origin and destination station, broken into one step per line. Each step carries the line, its colour, the direction of travel, boarding and alighting stations in both Persian and English, the number of stops, the in-vehicle minutes and the full station sequence. The plan also reports total minutes, ride vs transfer minutes, route distance in km, whether the whole route is step-free, and the cheapest single-journey fare that covers it.
// @Tags         Trip
// @Produce      json
// @Param        origin  query  string  true  "Origin station ID (e.g. L1-01)"
// @Param        dest    query  string  true  "Destination station ID (e.g. L2-05)"
// @Success      200  {object}  models.TripPlan
// @Failure      400  {object}  models.APIError
// @Router       /trip [get]
func PlanTrip(c *fiber.Ctx) error {
	origin := c.Query("origin")
	dest := c.Query("dest")
	if origin == "" || dest == "" {
		return badRequest(c, "origin and dest query parameters are required")
	}

	plan, err := services.PlanTrip(origin, dest)
	if err != nil {
		return badRequest(c, err.Error())
	}
	return c.JSON(plan)
}
