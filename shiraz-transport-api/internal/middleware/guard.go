package middleware

import (
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/gofiber/fiber/v2"

	"shiraztransport/internal/models"
)

// This file holds the abuse controls that sit in front of the handlers. They
// exist because the per-IP rate limiter alone is not enough:
//
//   - the limiter is per IP, so a botnet spreads across many keys and each one
//     stays under the cap while the process as a whole falls over. The
//     concurrency guard puts a ceiling on the damage regardless of key count.
//   - not all requests cost the same. /health is a map lookup; /trip runs
//     Dijkstra and /geojson serialises the whole network. Charging both against
//     one budget means the cheap ceiling is also the expensive ceiling.
//   - a request can be made expensive before it ever reaches a handler, by
//     stuffing the query string. Bounding it is cheaper than parsing it.

// heavyPrefixes are the endpoints whose answers cost meaningful CPU or lean on
// an upstream API, and which therefore get their own tighter per-IP budget.
var heavyPrefixes = []string{
	"/api/v2/trip",
	"/api/v2/bus/trip",
	"/api/v2/bus/stops/nearby",
	"/api/v2/bus/stops/search",
	"/api/v2/terminals/nearby",
	"/api/v2/terminals/search",
	"/api/v2/rail/stations/nearby",
	"/api/v2/rail/stations/search",
	"/api/v2/geojson",
	"/api/v2/gtfs.zip",
	"/api/v2/stations/search",
	"/api/v2/stations/nearby",
	"/api/v2/stations/geojson",
	"/api/v2/stations/osm",
	"/api/v2/schedules/calculate",
	"/api/v2/osm/",
	"/api/v2/history",
	"/swagger",
}

// writablePrefix is the only subtree that accepts writes.
const writablePrefix = "/api/v2/history"

func isWritablePath(path string) bool {
	path = strings.ToLower(path)
	return path == writablePrefix || strings.HasPrefix(path, writablePrefix+"/")
}

// isHeavyPath reports whether a path is billed against the heavy budget. Fiber
// routes case-insensitively, so /api/v2/TRIP reaches the same handler; comparing
// the raw path would let a client skip this budget by changing a letter's case.
func isHeavyPath(path string) bool {
	path = strings.ToLower(path)
	if strings.HasSuffix(path, "/geojson") {
		return true
	}
	for _, p := range heavyPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// concurrencyGuard caps the number of requests in flight process-wide.
//
// It rejects rather than queues. Under a flood, queuing is the failure mode:
// every waiting request still holds its connection, its buffers and its slot in
// the scheduler, so the memory footprint grows with the attack until the
// container is OOM-killed and every client — attacker and legitimate alike —
// gets nothing. Failing the excess immediately keeps the working set bounded
// and the accepted requests fast.
func concurrencyGuard(max int) fiber.Handler {
	if max <= 0 {
		return func(c *fiber.Ctx) error { return c.Next() }
	}

	var inFlight int64
	limit := int64(max)

	return func(c *fiber.Ctx) error {
		if n := atomic.AddInt64(&inFlight, 1); n > limit {
			atomic.AddInt64(&inFlight, -1)
			// Retry-After lets a well-behaved client back off instead of
			// hot-looping, which is the difference between a spike that drains
			// and one that sustains itself.
			c.Set(fiber.HeaderRetryAfter, "1")
			return c.Status(fiber.StatusServiceUnavailable).JSON(models.APIError{
				Error:   "server is at capacity — try again shortly",
				Code:    "overloaded",
				Details: "too many requests in flight",
			})
		}
		defer atomic.AddInt64(&inFlight, -1)
		return c.Next()
	}
}

// requestGuard refuses non-read methods outside /history and oversized queries before any handler runs.
func requestGuard(maxQueryBytes int) fiber.Handler {
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		case fiber.MethodPost, fiber.MethodDelete:
			if isWritablePath(c.Path()) {
				break
			}
			fallthrough
		default:
			allow := "GET, HEAD, OPTIONS"
			if isWritablePath(c.Path()) {
				allow = "GET, HEAD, OPTIONS, POST, DELETE"
			}
			c.Set(fiber.HeaderAllow, allow)
			return c.Status(fiber.StatusMethodNotAllowed).JSON(models.APIError{
				Error:   "this API is read-only",
				Code:    "method_not_allowed",
				Details: "only " + allow + " are accepted here; got " + c.Method(),
			})
		}

		if maxQueryBytes > 0 {
			if n := len(c.Context().QueryArgs().QueryString()); n > maxQueryBytes {
				return c.Status(fiber.StatusRequestURITooLong).JSON(models.APIError{
					Error: "query string is too long",
					Code:  "query_too_long",
					Details: "query string is " + strconv.Itoa(n) +
						" bytes; the maximum is " + strconv.Itoa(maxQueryBytes),
				})
			}
		}

		return c.Next()
	}
}
