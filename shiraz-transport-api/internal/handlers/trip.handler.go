package handlers

import (
	"fmt"
	"strconv"

	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// PlanTrip godoc
// @Summary      Plan a trip
// @Description  Returns the fastest route between two points, broken into one step per line. Each step carries the line, its colour, the direction of travel, boarding and alighting stations in both Persian and English, the number of stops, the in-vehicle minutes and the full station sequence. The plan also reports total minutes, ride vs transfer minutes, route distance in km, whether the whole route is step-free, and the cheapest single-journey fare that covers it.
// @Description
// @Description  Each end may be given either as a station ID (`origin`, `dest`) or as coordinates (`from_lat`/`from_lon`, `to_lat`/`to_lon`), and the two forms can be mixed. With coordinates the nearest few stations are tried at each end and the pair with the lowest walk + ride + walk total wins, so the answer can board a station that is not the closest one. Walking legs and a door-to-door total are then included.
// @Description
// @Description  `wheelchair=true` routes only through step-free stations, which can pick a different path rather than merely flagging the usual one. `depart_at=HH:MM` adds real boarding and arrival times from each line's timetable for that service day, including the wait for the first train — time the plan's own total does not count.
// @Tags         Trip
// @Produce      json
// @Param        origin      query  string   false  "Origin station ID (e.g. L1-01)"
// @Param        dest        query  string   false  "Destination station ID (e.g. L2-05)"
// @Param        from_lat    query  number   false  "Origin latitude, instead of origin"
// @Param        from_lon    query  number   false  "Origin longitude, instead of origin"
// @Param        to_lat      query  number   false  "Destination latitude, instead of dest"
// @Param        to_lon      query  number   false  "Destination longitude, instead of dest"
// @Param        wheelchair  query  boolean  false  "Route only through step-free stations"
// @Param        depart_at   query  string   false  "Departure time HH:MM; empty means now in the city's timezone"
// @Param        date        query  string   false  "Service date as YYYY-MM-DD for depart_at (default: today)"
// @Param        holiday     query  boolean  false  "Force the holiday timetable; omit to resolve it from the calendar"
// @Param        max_walk    query  int      false  "Longest walk to a station in metres (default 2000)"
// @Success      200  {object}  models.TripResponse
// @Failure      400  {object}  models.APIError
// @Router       /trip [get]
func PlanTrip(c *fiber.Ctx) error {
	from, err := endpointFrom(c, "origin", "from_lat", "from_lon")
	if err != nil {
		return badRequest(c, err.Error())
	}
	to, err := endpointFrom(c, "dest", "to_lat", "to_lon")
	if err != nil {
		return badRequest(c, err.Error())
	}
	if from == nil || to == nil {
		return badRequest(c, "give each end as a station ID (origin, dest) or as coordinates (from_lat/from_lon, to_lat/to_lon)")
	}

	opts := services.TripOptions{Wheelchair: queryBool(c, "wheelchair")}
	maxWalk := c.QueryInt("max_walk", 0)

	resp, err := services.PlanJourney(*from, *to, opts, maxWalk)
	if err != nil {
		return badRequest(c, err.Error())
	}

	// depart_at is opt-in: without it the answer is a pure function of the
	// datasets and stays cacheable. With it the response depends on the clock,
	// so it must not be stored by a shared cache.
	departAt, wantSchedule := c.Queries()["depart_at"]
	if wantSchedule {
		on, err := serviceDateParam(c)
		if err != nil {
			return badRequest(c, err.Error())
		}

		// The timetable lookup starts when the rider reaches the platform, not
		// when they leave the house.
		accessWalk := 0
		if resp.WalkToOrigin != nil {
			accessWalk = resp.WalkToOrigin.Minutes
		}

		sched, err := services.ScheduleTripOn(&resp.TripPlan, departAt, accessWalk, holidayOverride(c), on)
		if err != nil {
			return badRequest(c, err.Error())
		}
		resp.Schedule = sched

		// Waiting for a train is journey time. Fold it into the door-to-door
		// figure so the two numbers cannot disagree.
		if sched.ArriveAt != "" {
			resp.DoorToDoorMinutes = resp.WalkMinutes + sched.TotalMinutes
		}

		// An answer that depends on the wall clock, or on a timetable window
		// that ends today, must not be reused by a CDN or a browser cache.
		c.Set(fiber.HeaderCacheControl, "no-store")
	}

	return c.JSON(resp)
}

// endpointFrom reads one end of the journey from either a station ID parameter
// or a lat/lon pair. It returns nil when neither was given, and an error when
// only half a coordinate pair was.
func endpointFrom(c *fiber.Ctx, idParam, latParam, lonParam string) (*services.Endpoint, error) {
	if id := c.Query(idParam); id != "" {
		e := services.StationEndpoint(id)
		return &e, nil
	}

	latRaw, lonRaw := c.Query(latParam), c.Query(lonParam)
	if latRaw == "" && lonRaw == "" {
		return nil, nil
	}
	if latRaw == "" || lonRaw == "" {
		return nil, fmt.Errorf("%s and %s must be given together", latParam, lonParam)
	}

	lat, err := strconv.ParseFloat(latRaw, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: expected a number", latParam)
	}
	lon, err := strconv.ParseFloat(lonRaw, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: expected a number", lonParam)
	}
	e := services.CoordEndpoint(lat, lon)
	return &e, nil
}

// queryBool accepts the spellings a browser or a shell is likely to send.
func queryBool(c *fiber.Ctx, name string) bool {
	switch c.Query(name) {
	case "1", "true", "TRUE", "True", "yes", "on":
		return true
	}
	return false
}
