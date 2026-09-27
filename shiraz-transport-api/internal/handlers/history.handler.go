package handlers

import (
	"encoding/json"
	"errors"
	"strings"

	"shiraztransport/internal/models"
	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

func HistoryNoStore(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Next()
}

func historyToken(c *fiber.Ctx) string {
	if t := strings.TrimSpace(c.Get(services.HistoryTokenHeader)); t != "" {
		return t
	}
	auth := c.Get(fiber.HeaderAuthorization)
	if scheme, tok, ok := strings.Cut(auth, " "); ok && strings.EqualFold(scheme, "Bearer") {
		return strings.TrimSpace(tok)
	}
	return ""
}

func historyError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, services.ErrHistoryDisabled):
		return unavailable(c, err.Error())
	case errors.Is(err, services.ErrHistoryUnavailable):
		return unavailable(c, "route history store is unavailable — try again shortly")
	case errors.Is(err, services.ErrHistoryBadToken):
		return unauthorized(c, "a valid history token is required; get one from POST /history/token and send it as "+services.HistoryTokenHeader)
	case errors.Is(err, services.ErrHistoryBadEntry):
		return badRequest(c, err.Error())
	default:
		var match *services.BusStopMatchError
		if errors.As(err, &match) {
			return busError(c, err)
		}
		return internalError(c, "route history failed unexpectedly; try again")
	}
}

// MintHistoryToken godoc
// @Summary      Get an anonymous history token
// @Description  Issues an opaque, server-signed token that is the client's only identity: keep it and send it as `X-History-Token` (or `Authorization: Bearer …`). Losing it loses the history; minting stores nothing server-side.
// @Tags         History
// @Produce      json
// @Success      201  {object}  models.HistoryToken
// @Failure      503  {object}  models.APIError  "History is disabled or Redis is unreachable"
// @Router       /history/token [post]
func MintHistoryToken(c *fiber.Ctx) error {
	tok, err := services.MintHistoryToken()
	if err != nil {
		return historyError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(tok)
}

// RecordHistory godoc
// @Summary      Remember a trip
// @Description  Appends a trip. `mode` is `metro` (station IDs) or `bus` (stop IDs or names; an ambiguous name is refused with candidates). Only IDs, mode, wheelchair flag and a timestamp are stored; re-recording the newest route refreshes its timestamp.
// @Tags         History
// @Accept       json
// @Produce      json
// @Security     HistoryToken
// @Param        body             body    models.HistoryInput  true  "The trip"
// @Success      201  {object}  models.HistoryEntry
// @Failure      400  {object}  models.APIError
// @Failure      401  {object}  models.APIError
// @Failure      404  {object}  models.APIError  "A bus stop name matched nothing"
// @Failure      503  {object}  models.APIError
// @Router       /history [post]
func RecordHistory(c *fiber.Ctx) error {
	var in models.HistoryInput
	if err := json.Unmarshal(c.Body(), &in); err != nil {
		return badRequest(c, "body must be JSON: {\"mode\":\"metro\",\"origin\":\"L1-01\",\"dest\":\"L2-05\"}")
	}
	entry, err := services.RecordHistory(c.UserContext(), historyToken(c), in)
	if err != nil {
		return historyError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(entry)
}

// GetHistory godoc
// @Summary      List remembered trips
// @Description  The caller's trips, newest first, with names resolved from the current dataset. Reading resets the idle expiry.
// @Tags         History
// @Produce      json
// @Security     HistoryToken
// @Param        limit            query   int     false  "Return at most this many (default all)"
// @Success      200  {object}  models.HistoryResponse
// @Failure      401  {object}  models.APIError
// @Failure      503  {object}  models.APIError
// @Router       /history [get]
func GetHistory(c *fiber.Ctx) error {
	out, err := services.ListHistory(c.UserContext(), historyToken(c), c.QueryInt("limit", 0))
	if err != nil {
		return historyError(c, err)
	}
	return c.JSON(out)
}

// GetFrequentHistory godoc
// @Summary      Most-used routes
// @Description  Distinct routes ranked by times recorded, then recency — "your usual trips".
// @Tags         History
// @Produce      json
// @Security     HistoryToken
// @Param        limit            query   int     false  "Return at most this many (default 5)"
// @Success      200  {object}  models.FrequentRoutesResponse
// @Failure      401  {object}  models.APIError
// @Failure      503  {object}  models.APIError
// @Router       /history/frequent [get]
func GetFrequentHistory(c *fiber.Ctx) error {
	out, err := services.FrequentHistory(c.UserContext(), historyToken(c), c.QueryInt("limit", 5))
	if err != nil {
		return historyError(c, err)
	}
	return c.JSON(out)
}

// ClearHistory godoc
// @Summary      Forget all remembered trips
// @Description  Deletes everything stored for the token; the token stays usable.
// @Tags         History
// @Security     HistoryToken
// @Success      204  "Deleted"
// @Failure      401  {object}  models.APIError
// @Failure      503  {object}  models.APIError
// @Router       /history [delete]
func ClearHistory(c *fiber.Ctx) error {
	if err := services.ClearHistory(c.UserContext(), historyToken(c)); err != nil {
		return historyError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
