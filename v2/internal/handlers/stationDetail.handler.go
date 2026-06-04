package handlers

import (
	"shirazMetro/internal/configs"

	"github.com/gofiber/fiber/v2"
)

// GetStationByID godoc
// @Summary      Get a station by ID
// @Description  Returns full detail for a single station by its ID (e.g. "L1-01", "L2-09").
// @Tags         Stations
// @Produce      json
// @Param        stationId  path      string  true  "Station ID (e.g. L1-01)"
// @Success      200        {object}  models.RichStation
// @Failure      404        {object}  map[string]string
// @Router       /stations/{stationId} [get]
func GetStationByID(c *fiber.Ctx) error {
	stationID := c.Params("stationId")

	// Search Line 1
	for _, s := range configs.LineOneStations.StationsList {
		if s.ID == stationID {
			return c.JSON(s)
		}
	}

	// Search Line 2
	for _, s := range configs.LineTwoStations.StationsList {
		if s.ID == stationID {
			return c.JSON(s)
		}
	}

	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
		"error": "station not found: " + stationID,
	})
}

// GetAllStationsRich godoc
// @Summary      Get all stations
// @Description  Returns all rich stations across every line (Line 1 + Line 2), ordered by line then by station order.
// @Tags         Stations
// @Produce      json
// @Success      200  {array}  models.RichStation
// @Router       /stations/all [get]
func GetAllStationsRich(c *fiber.Ctx) error {
	all := append(
		configs.LineOneStations.StationsList,
		configs.LineTwoStations.StationsList...,
	)
	return c.JSON(all)
}
