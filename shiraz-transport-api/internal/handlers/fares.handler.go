package handlers

import (
	"shiraztransport/internal/configs"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// GetFares godoc
// @Summary      Get all fares
// @Description  Returns all ticket types and prices (single, return, 10-trip, monthly, student, elderly, disabled).
// @Tags         Fares
// @Produce      json
// @Success      200  {object}  models.FareList
// @Router       /fares [get]
func GetFares(c *fiber.Ctx) error {
	return c.JSON(configs.MetroFares)
}

// GetFareByID godoc
// @Summary      Get a single fare
// @Description  Returns one ticket product by its ID (e.g. "single", "10trip", "monthly").
// @Tags         Fares
// @Produce      json
// @Param        fareId  path      string  true  "Fare ID (e.g. single)"
// @Success      200     {object}  models.Fare
// @Failure      404     {object}  models.APIError
// @Router       /fares/{fareId} [get]
func GetFareByID(c *fiber.Ctx) error {
	fareID := c.Params("fareId")

	if f, ok := store.FareByID(fareID); ok {
		return c.JSON(f)
	}
	return notFound(c, "fare not found: "+fareID)
}
