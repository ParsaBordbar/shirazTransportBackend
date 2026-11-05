package handlers

import (
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// GetOverpassStations godoc
// @Summary      OSM subway stations (Overpass)
// @Description  Subway station nodes inside the city's bounding box, queried from the Overpass API and cached for 24 hours. Three public mirrors are tried in order, and stale data is served if every mirror is down. Includes the raw OSM tag map alongside the parsed fields.
// @Tags         OSM
// @Produce      json
// @Success      200  {object}  services.OverpassDataset
// @Failure      502  {object}  models.APIError
// @Router       /osm/overpass/stations [get]
func GetOverpassStations(c *fiber.Ctx) error {
	return respondOverpass(c, services.OverpassStations)
}

// GetOverpassLines godoc
// @Summary      OSM subway routes (Overpass)
// @Description  Subway route relations for the city from the Overpass API, including colour, terminus names and the ordered list of stop node IDs. Cached for 24 hours.
// @Tags         OSM
// @Produce      json
// @Success      200  {object}  services.OverpassDataset
// @Failure      502  {object}  models.APIError
// @Router       /osm/overpass/lines [get]
func GetOverpassLines(c *fiber.Ctx) error {
	return respondOverpass(c, services.OverpassLines)
}

// GetOverpassEntrances godoc
// @Summary      OSM station entrances (Overpass)
// @Description  Subway entrance and stop-position nodes for the city, with wheelchair tags where OSM has them. Cached for 24 hours.
// @Tags         OSM
// @Produce      json
// @Success      200  {object}  services.OverpassDataset
// @Failure      502  {object}  models.APIError
// @Router       /osm/overpass/entrances [get]
func GetOverpassEntrances(c *fiber.Ctx) error {
	return respondOverpass(c, services.OverpassEntrances)
}

// GetOverpassAmenities godoc
// @Summary      OSM amenities near the network (Overpass)
// @Description  Bus stops, bicycle parking, car parks, ATMs and taxi ranks inside the city's bounding box — the last-mile context around metro stations. Cached for 24 hours.
// @Tags         OSM
// @Produce      json
// @Success      200  {object}  services.OverpassDataset
// @Failure      502  {object}  models.APIError
// @Router       /osm/overpass/amenities [get]
func GetOverpassAmenities(c *fiber.Ctx) error {
	return respondOverpass(c, services.OverpassAmenities)
}

func respondOverpass(c *fiber.Ctx, fetch func() (*services.OverpassDataset, error)) error {
	ds, err := fetch()
	if err != nil {
		return upstreamFailed(c, "overpass lookup failed: "+err.Error())
	}
	return c.JSON(ds)
}
