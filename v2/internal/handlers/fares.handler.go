package handlers

import (
	"shirazMetro/internal/configs"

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
