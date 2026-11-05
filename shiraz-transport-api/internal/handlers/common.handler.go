package handlers

import (
	"errors"
	"strconv"

	"shiraztransport/internal/models"
	"shiraztransport/internal/services"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

// Every error response goes through these helpers so the payload shape is
// identical across the API (previously each handler built its own fiber.Map).

func errorJSON(c *fiber.Ctx, status int, code, msg string) error {
	return c.Status(status).JSON(models.APIError{Error: msg, Code: code})
}

func badRequest(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusBadRequest, "bad_request", msg)
}

func notFound(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusNotFound, "not_found", msg)
}

func unauthorized(c *fiber.Ctx, msg string) error {
	c.Set(fiber.HeaderWWWAuthenticate, `Bearer realm="history"`)
	return errorJSON(c, fiber.StatusUnauthorized, "unauthorized", msg)
}

func unavailable(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusServiceUnavailable, "unavailable", msg)
}

func upstreamFailed(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusBadGateway, "upstream_failed", msg)
}

func internalError(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusInternalServerError, "internal_error", msg)
}

// nearbyQuery parses the lat/lon/radius triple the nearby endpoints share.
// The error, when set, is the message for the 400.
func nearbyQuery(c *fiber.Ctx) (lat, lon float64, radius int, err error) {
	latStr, lonStr := c.Query("lat"), c.Query("lon")
	if latStr == "" || lonStr == "" {
		return 0, 0, 0, errors.New("lat and lon query parameters are required")
	}
	lat, err = strconv.ParseFloat(latStr, 64)
	if err != nil || lat < -90 || lat > 90 {
		return 0, 0, 0, errors.New("lat must be a number between -90 and 90")
	}
	lon, err = strconv.ParseFloat(lonStr, 64)
	if err != nil || lon < -180 || lon > 180 {
		return 0, 0, 0, errors.New("lon must be a number between -180 and 180")
	}
	radius = c.QueryInt("radius", 0)
	if radius < 0 {
		return 0, 0, 0, errors.New("radius must not be negative")
	}
	return lat, lon, radius, nil
}

// sendRendered answers with value() marshalled once and reused, for payloads that
// are large and pure functions of the datasets. key must come from a closed set.
func sendRendered(c *fiber.Ctx, key string, value func() any) error {
	body := services.Rendered(key, value)
	if body == nil {
		return internalError(c, "could not render the response")
	}
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Send(body)
}

func knownLine(id string) bool {
	return len(store.StationsOnLine(id)) > 0
}

// NotFoundHandler answers unmatched routes with the standard error shape
// instead of Fiber's plain-text default, and points callers at the docs.
func NotFoundHandler(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(models.APIError{
		Error:   "no such endpoint: " + c.Method() + " " + c.Path(),
		Code:    "not_found",
		Details: "see /swagger/ for the full API surface",
	})
}
