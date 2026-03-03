package handlers

import (
	"shirazMetro/internal/configs"

	"github.com/gofiber/fiber/v2"
)

func GetMetroSchedule(c *fiber.Ctx) error {
	return c.JSON(configs.MetroSchedules)
}