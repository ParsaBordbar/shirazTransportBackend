package handlers

import (
	"shirazMetro/internal/models"
	"shirazMetro/internal/store"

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

func unavailable(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusServiceUnavailable, "unavailable", msg)
}

func upstreamFailed(c *fiber.Ctx, msg string) error {
	return errorJSON(c, fiber.StatusBadGateway, "upstream_failed", msg)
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
