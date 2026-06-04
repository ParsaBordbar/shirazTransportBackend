package handlers

import (
	"shirazMetro/internal/configs"

	"github.com/gofiber/fiber/v2"
)

// GetMetroSchedule godoc
// @Summary      Get full schedule (legacy)
// @Description  Returns the full Line 1 schedule for all 4 combinations: weekday forward/backward and holiday forward/backward. Prefer GET /lines/line1/schedule.
// @Tags         Legacy
// @Produce      json
// @Success      200  {object}  models.MetroSchedules
// @Router       /schedules [get]
func GetMetroSchedule(c *fiber.Ctx) error {
	return c.JSON(configs.MetroSchedules)
}
