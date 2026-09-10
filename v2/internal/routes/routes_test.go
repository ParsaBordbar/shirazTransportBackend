package routes

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"strings"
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
	"/api/v2/lines/line2/schedule",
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
	"/api/v2/trip?origin=L1-01&dest=L1-12&depart_at=08:07",
	"/api/v2/trip?origin=L1-01&dest=L2-06&wheelchair=true",
	"/api/v2/trip?from_lat=29.6100&from_lon=52.5300&to_lat=29.5600&to_lon=52.5900",
	"/api/v2/schedules",
	"/api/v2/schedules/calculate?origin=L1-01&dest=L1-10",
	"/api/v2/schedules/next?station=L1-01",
	"/api/v2/schedules/calculate?origin=L2-01&dest=L2-06",
	"/api/v2/schedules/calculate?origin=L2-06&dest=L2-01&holiday=true",
	"/api/v2/schedules/next?station=L2-05&at=08:00",
	"/api/v2/trip?origin=L1-01&dest=L2-01&depart_at=08:00",
	"/api/v2/geojson",
	"/api/v2/calendar/today",
	"/api/v2/calendar/month",
	"/api/v2/calendar/month?year=1405&month=1",
	"/api/v2/calendar/year?year=1405",
	"/api/v2/calendar/holidays",
	"/api/v2/calendar/service",
	"/api/v2/calendar/service?date=2026-03-21",
	"/api/v2/calendar/status",
	"/api/v2/schedules/next?station=L1-01&date=2026-03-21",
	"/api/v2/bus/routes",
	"/api/v2/bus/routes?stop=BS-001",
	"/api/v2/bus/routes?stop=%D9%BE%D8%A7%DB%8C%D8%A7%D9%86%D9%87%20%D9%86%D9%85%D8%A7%D8%B2%DB%8C",
	"/api/v2/bus/routes/70",
	"/api/v2/bus/routes/27b",
	"/api/v2/bus/stops",
	"/api/v2/bus/stops?limit=5",
	"/api/v2/bus/stops/search?q=%D9%85%D8%B9%D8%A7%D9%84%DB%8C",
	"/api/v2/bus/stops/BS-001",
	"/api/v2/bus/connections",
	"/api/v2/stations/L1-13/bus",
	"/api/v2/bus/trip?from=%D9%BE%D8%A7%DB%8C%D8%A7%D9%86%D9%87%20%D9%86%D9%85%D8%A7%D8%B2%DB%8C&to=%D8%B4%D9%87%D8%B1%DA%A9%20%DA%AF%D9%84%D8%B3%D8%AA%D8%A7%D9%86",
	"/api/v2/bus/trip?from=BS-001&to=BS-020",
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
		"/api/v2/bus/stops/search?q=%D9%86%D9%85%D8%A7%D8%B2%DB%8C",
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
		{"/api/v2/bus/routes/999", fiber.StatusNotFound, "not_found"},
		{"/api/v2/bus/stops/BS-999", fiber.StatusNotFound, "not_found"},
		{"/api/v2/bus/stops/search", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/bus/routes?stop=%D8%A7%DB%8C%D8%B3%D8%AA%DA%AF%D8%A7%D9%87", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/bus/routes?stop=xyzzy", fiber.StatusNotFound, "not_found"},
		{"/api/v2/stations/L9-99/bus", fiber.StatusNotFound, "not_found"},
		{"/api/v2/bus/trip?from=%D9%86%D9%85%D8%A7%D8%B2%DB%8C", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/bus/trip?from=%D9%86%D9%85%D8%A7%D8%B2%DB%8C&to=%D9%86%D9%85%D8%A7%D8%B2%DB%8C", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/bus/trip?from=%D8%A7%DB%8C%D8%B3%D8%AA%DA%AF%D8%A7%D9%87&to=%D9%86%D9%85%D8%A7%D8%B2%DB%8C", fiber.StatusBadRequest, "bad_request"},
		{"/api/v2/bus/trip?from=xyzzy&to=%D9%86%D9%85%D8%A7%D8%B2%DB%8C", fiber.StatusNotFound, "not_found"},
		{"/api/v2/bus/trip?from=L1-13&to=%D9%86%D9%85%D8%A7%D8%B2%DB%8C", fiber.StatusNotFound, "not_found"},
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

// The GTFS feed is a zip, not JSON, so it sits outside the offline-routes sweep
// and needs its own checks: served as an archive, named for download, and
// actually openable.
func TestGTFSFeedRouteServesAnArchive(t *testing.T) {
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/gtfs.zip", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get(fiber.HeaderContentType); ct != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", ct)
	}
	if cd := resp.Header.Get(fiber.HeaderContentDisposition); !strings.Contains(cd, ".zip") {
		t.Errorf("Content-Disposition = %q, should name a .zip download", cd)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatalf("response is not a readable zip: %v", err)
	}
}

// A plan with clock times goes stale the moment the clock moves, so it must not
// be stored by a browser or a CDN — while the same plan without depart_at is
// pure dataset and keeps the full static window.
func TestTimeAwareTripIsNotCached(t *testing.T) {
	timed, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/trip?origin=L1-01&dest=L1-12&depart_at=08:07", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer timed.Body.Close()
	if cc := timed.Header.Get(fiber.HeaderCacheControl); cc != "no-store" {
		t.Errorf("Cache-Control = %q for a time-aware plan, want no-store", cc)
	}

	plain, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/trip?origin=L1-01&dest=L1-12", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Body.Close()
	if cc := plain.Header.Get(fiber.HeaderCacheControl); !strings.Contains(cc, "max-age") {
		t.Errorf("Cache-Control = %q for a static plan, want a max-age", cc)
	}
}

// The calendar endpoints answer "what is today" and must not be cached as static data.
func TestCalendarIsNotCachedAsStaticData(t *testing.T) {
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/calendar/service", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if cc := resp.Header.Get(fiber.HeaderCacheControl); cc != "public, max-age=300" {
		t.Errorf("Cache-Control = %q, want the short live-data window", cc)
	}
}

// A bad year or month is a client error, not silently the current month.
func TestCalendarRejectsBadParameters(t *testing.T) {
	for _, route := range []string{
		"/api/v2/calendar/month?month=13",
		"/api/v2/calendar/month?year=abc",
		"/api/v2/calendar/service?date=2026-13-40",
	} {
		if status, body := get(t, route); status != fiber.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400; body: %s", route, status, body)
		}
	}
}
