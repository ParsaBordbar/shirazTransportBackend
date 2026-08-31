package routes

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"testing"

	"shirazMetro/internal/configs"
	"shirazMetro/internal/middleware"
	"shirazMetro/internal/store"

	"github.com/gofiber/fiber/v2"
)

var app *fiber.App

func TestMain(m *testing.M) {
	os.Setenv("OSM_URL", "https://nominatim.openstreetmap.org")
	if err := configs.LoadEnv(); err != nil {
		panic("configs.LoadEnv: " + err.Error())
	}
	if err := configs.LoadAll(); err != nil {
		panic("configs.LoadAll: " + err.Error())
	}
	if err := store.Build(); err != nil {
		panic("store.Build: " + err.Error())
	}

	app = fiber.New()
	// These tests exercise routing and payload shape, and every request here
	// shares one client key. Leaving the limiters on would mean a future batch
	// of routes silently starts failing as 429s; throttling has its own tests in
	// internal/middleware.
	opts := middleware.DefaultOptions()
	opts.RateLimitPerMin = 0
	opts.HeavyRateLimitPerMin = 0
	middleware.Register(app, opts)
	Register(app)
	app.Use(func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNotFound) })

	os.Exit(m.Run())
}

func get(t *testing.T, target string) (int, []byte) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, target, nil), -1)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s: reading body: %v", target, err)
	}
	return resp.StatusCode, body
}

var offlineRoutes = []string{
	"/api/v2/health",
	"/api/v2/info",
	"/api/v2/stats",
	"/api/v2/lines",
	"/api/v2/lines/line1",
	"/api/v2/lines/line1/stations",
	"/api/v2/lines/line1/schedule",
	"/api/v2/lines/line1/geojson",
	"/api/v2/stations/all",
	"/api/v2/stations/all?line=line1&interchange=true",
	"/api/v2/stations/search?q=zandiyeh",
	"/api/v2/stations/nearby?lat=29.61&lon=52.53",
	"/api/v2/stations/geojson",
	"/api/v2/stations/L1-01",
	"/api/v2/stations/L1-01/neighbors",
	"/api/v2/interchanges",
	"/api/v2/fares",
	"/api/v2/trip?origin=L1-01&dest=L2-05",
	"/api/v2/schedules",
	"/api/v2/schedules/calculate?origin=L1-01&dest=L1-10",
	"/api/v2/schedules/next?station=L1-01",
	"/api/v2/geojson",
}

func TestOfflineRoutesReturnJSON200(t *testing.T) {
	for _, route := range offlineRoutes {
		t.Run(route, func(t *testing.T) {
			status, body := get(t, route)
			if status != fiber.StatusOK {
				t.Fatalf("status = %d, want 200; body: %s", status, body)
			}
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				t.Fatalf("response is not valid JSON: %v", err)
			}
		})
	}
}

func TestLiteralStationRoutesBeatTheWildcard(t *testing.T) {
	for _, route := range []string{
		"/api/v2/stations/all",
		"/api/v2/stations/search?q=zandiyeh",
		"/api/v2/stations/nearby?lat=29.61&lon=52.53",
		"/api/v2/stations/geojson",
	} {
		if status, body := get(t, route); status != fiber.StatusOK {
			t.Errorf("GET %s = %d, want 200 — the :stationId wildcard may be shadowing it; body: %s", route, status, body)
		}
	}
}

func TestErrorsUseTheStandardShape(t *testing.T) {
	cases := []struct {
		route string
		want  int
		code  string
	}{
		{"/api/v2/stations/NOPE", fiber.StatusNotFound, "not_found"},
		{"/api/v2/lines/line99", fiber.StatusNotFound, "not_found"},
		{"/api/v2/fares/nope", fiber.StatusNotFound, "not_found"},
		{"/api/v2/trip?origin=L1-01", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/trip?origin=L1-01&dest=NOPE", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/trip?origin=L1-05&dest=L1-05", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/schedules/next", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/stations/nearby?lat=abc&lon=52.5", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/stations/search", fiber.StatusBadRequest, "bad_request"},
	}

	for _, tc := range cases {
		t.Run(tc.route, func(t *testing.T) {
			status, body := get(t, tc.route)
			if status != tc.want {
				t.Fatalf("status = %d, want %d; body: %s", status, tc.want, body)
			}
			var e struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}
			if err := json.Unmarshal(body, &e); err != nil {
				t.Fatalf("error response is not valid JSON: %v", err)
			}
			if e.Code != tc.code {
				t.Errorf("code = %q, want %q", e.Code, tc.code)
			}
			if e.Error == "" {
				t.Error("error message is empty")
			}
		})
	}
}

func TestTripIsDirectionSymmetric(t *testing.T) {
	type plan struct {
		TotalMinutes int `json:"total_minutes"`
		TotalStops   int `json:"total_stops"`
		Transfers    int `json:"transfers"`
	}

	pairs := [][2]string{
		{"L1-01", "L1-20"},
		{"L1-01", "L2-05"},
		{"L1-05", "L1-15"},
	}

	for _, p := range pairs {
		var there, back plan
		_, b1 := get(t, "/api/v2/trip?origin="+p[0]+"&dest="+p[1])
		_, b2 := get(t, "/api/v2/trip?origin="+p[1]+"&dest="+p[0])
		if err := json.Unmarshal(b1, &there); err != nil {
			t.Fatalf("%s -> %s: %v", p[0], p[1], err)
		}
		if err := json.Unmarshal(b2, &back); err != nil {
			t.Fatalf("%s -> %s: %v", p[1], p[0], err)
		}

		if there.TotalMinutes != back.TotalMinutes {
			t.Errorf("%s->%s takes %d min but %s->%s takes %d",
				p[0], p[1], there.TotalMinutes, p[1], p[0], back.TotalMinutes)
		}
		if there.TotalStops != back.TotalStops {
			t.Errorf("%s->%s has %d stops but the reverse has %d",
				p[0], p[1], there.TotalStops, back.TotalStops)
		}
	}
}

func TestCORSAllowsLocalhostOrigin(t *testing.T) {
	req := httptest.NewRequest(fiber.MethodOptions, "/api/v2/lines", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "GET")

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got == "" {
		t.Error("preflight from http://localhost:5173 returned no Access-Control-Allow-Origin")
	}
	if got := resp.Header.Get("Access-Control-Allow-Methods"); got == "" {
		t.Error("preflight returned no Access-Control-Allow-Methods")
	}
}
