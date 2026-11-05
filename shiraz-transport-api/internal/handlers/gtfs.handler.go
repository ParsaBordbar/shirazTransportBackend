package handlers

import (
	"shiraztransport/internal/configs"
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetGTFSFeed godoc
// @Summary      Download the network as a GTFS feed
// @Description  Returns the whole network as a GTFS static feed (zip): agency, stops, routes, calendar, trips, stop_times, shapes, transfers, fares and English translations. This is the format OpenTripPlanner, Transitland, Navitia and mapping apps consume directly.
// @Description
// @Description  Only operational lines are exported — a GTFS feed asserts that service runs, so including an unbuilt line would route riders onto trains that do not exist. Line 2 carries weekday trips only, since it does not run on public holidays. Stop times come from the same segment costs `/trip` uses, so the feed and the trip planner cannot disagree.
// @Tags         Geo
// @Produce      application/zip
// @Success      200  {file}    binary
// @Failure      503  {object}  models.APIError
// @Router       /gtfs.zip [get]
func GetGTFSFeed(c *fiber.Ctx) error {
	feed := services.GTFSFeed()
	if len(feed) == 0 {
		return unavailable(c, "GTFS feed could not be generated")
	}

	c.Set(fiber.HeaderContentType, "application/zip")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+configs.City.ID+`-transport-gtfs.zip"`)
	return c.Send(feed)
}
