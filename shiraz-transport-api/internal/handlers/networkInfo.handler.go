package handlers

import (
	"shiraztransport/internal/configs"

	"github.com/gofiber/fiber/v2"
)

// GetNetworkInfo godoc
// @Summary      Get network info
// @Description  Returns general information about the Shiraz Metro network: operator, stats, contact details, accessibility, and geographic bounds.
// @Tags         Network
// @Produce      json
// @Success      200  {object}  models.NetworkInfo
// @Router       /info [get]
func GetNetworkInfo(c *fiber.Ctx) error {
	return c.JSON(configs.MetroNetworkInfo.Network)
}
