// Package citytest serves a synthetic city through the real middleware and routes.
// Testville shares nothing with the shipped data on purpose: line IDs that are not
// "lineN", a timezone with daylight saving, a Gregorian calendar, euros, German names
// and no buses. Anything still hard-coded to one city fails here.
package citytest

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/middleware"
	"shiraztransport/internal/routes"
	"shiraztransport/internal/store"

	"github.com/gofiber/fiber/v2"
)

var app *fiber.App

func TestMain(m *testing.M) {
	os.Setenv("OSM_URL", "https://nominatim.example.org")
	if err := configs.LoadEnv(); err != nil {
		panic(err)
	}
	if err := configs.LoadFS(os.DirFS("../configs/testdata/testville")); err != nil {
		panic(err)
	}
	if err := store.Build(); err != nil {
		panic(err)
	}
	app = fiber.New()
	opts := middleware.DefaultOptions()
	opts.RateLimitPerMin = 0
	opts.HeavyRateLimitPerMin = 0
	middleware.Register(app, opts)
	routes.Register(app)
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
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

func getJSON(t *testing.T, target string, into any) {
	t.Helper()
	code, body := get(t, target)
	if code != fiber.StatusOK {
		t.Fatalf("GET %s = %d: %s", target, code, body)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatalf("GET %s: %v in %s", target, err, body)
	}
}

// Text that could only have come from another city's data or from hard-coded values.
var foreign = regexp.MustCompile(`(?i)shiraz|شیراز|tehran|tir?an|\bIRR\b|toman|price_irr|\bjalali|weekday_fa|"line[0-9]"|L[0-9]-[0-9]`)

var everyOfflineRoute = []string{
	"/api/v2/health",
	"/api/v2/info",
	"/api/v2/stats",
	"/api/v2/lines",
	"/api/v2/lines/red",
	"/api/v2/lines/red/stations",
	"/api/v2/lines/red/schedule",
	"/api/v2/lines/red/geojson",
	"/api/v2/lines/green/geojson",
	"/api/v2/stations/all",
	"/api/v2/stations/search?q=mitte",
	"/api/v2/stations/nearby?lat=10.5&lon=20.5",
	"/api/v2/stations/geojson",
	"/api/v2/stations/R-2",
	"/api/v2/stations/R-2/neighbors",
	"/api/v2/stations/R-2/bus",
	"/api/v2/interchanges",
	"/api/v2/fares",
	"/api/v2/fares/single",
	"/api/v2/trip?origin=R-1&dest=B-3",
	"/api/v2/trip?origin=R-1&dest=B-3&depart_at=08:00",
	"/api/v2/trip?from_lat=10.59&from_lon=20.5&to_lat=10.5&to_lon=20.59",
	"/api/v2/bus/routes",
	"/api/v2/bus/stops",
	"/api/v2/bus/stops/search?q=x",
	"/api/v2/bus/stops/nearby?lat=10.5&lon=20.5",
	"/api/v2/bus/geojson",
	"/api/v2/bus/connections",
	"/api/v2/terminals",
	"/api/v2/terminals/search?q=x",
	"/api/v2/terminals/nearby?lat=10.5&lon=20.5",
	"/api/v2/terminals/geojson",
	"/api/v2/rail/stations",
	"/api/v2/rail/stations/search?q=x",
	"/api/v2/rail/stations/nearby?lat=10.5&lon=20.5",
	"/api/v2/rail/stations/geojson",
	"/api/v2/schedules",
	"/api/v2/schedules/calculate?origin=R-1&dest=R-2",
	"/api/v2/schedules/next?station=R-1&at=08:00",
	"/api/v2/calendar/today",
	"/api/v2/calendar/holidays",
	"/api/v2/calendar/service?date=2026-07-01",
	"/api/v2/calendar/status",
	"/api/v2/geojson",
}

func TestEveryRouteServesThisCityOnly(t *testing.T) {
	for _, target := range everyOfflineRoute {
		code, body := get(t, target)
		if code != fiber.StatusOK {
			t.Errorf("GET %s = %d: %s", target, code, body)
			continue
		}
		if !json.Valid(body) {
			t.Errorf("GET %s: invalid JSON", target)
		}
		if m := foreign.Find(body); m != nil {
			t.Errorf("GET %s leaks %q: %s", target, m, body)
		}
	}
}

func TestHealthAndInfoNameTheCity(t *testing.T) {
	var health struct {
		City string `json:"city"`
	}
	getJSON(t, "/api/v2/health", &health)
	if health.City != "testville" {
		t.Errorf("health city = %q", health.City)
	}
	var info struct {
		Timezone string `json:"timezone"`
	}
	getJSON(t, "/api/v2/info", &info)
	if info.Timezone != "Europe/Berlin" {
		t.Errorf("info timezone = %q, want the one from city.json", info.Timezone)
	}
}

func TestCityTimezoneIsTheClock(t *testing.T) {
	var today struct {
		Timezone string `json:"timezone"`
	}
	getJSON(t, "/api/v2/calendar/today", &today)
	if today.Timezone != "Europe/Berlin" {
		t.Errorf("today timezone = %q", today.Timezone)
	}
}

// segment_minutes prices the red line, the default the blue, city.json the transfer.
func TestTravelTimesComeFromThePack(t *testing.T) {
	var plan struct {
		TotalMinutes    int `json:"total_minutes"`
		RideMinutes     int `json:"ride_minutes"`
		TransferMinutes int `json:"transfer_minutes"`
		Fare            struct {
			ID       string `json:"id"`
			Price    int    `json:"price"`
			Currency string `json:"currency"`
		} `json:"fare"`
	}
	getJSON(t, "/api/v2/trip?origin=R-1&dest=B-3", &plan)
	if plan.RideMinutes != 7+4 || plan.TransferMinutes != 3 || plan.TotalMinutes != 14 {
		t.Errorf("ride %d, transfer %d, total %d; want 11, 3, 14", plan.RideMinutes, plan.TransferMinutes, plan.TotalMinutes)
	}
	// The day pass is cheaper but is not the price of one journey.
	if plan.Fare.ID != "single" || plan.Fare.Price != 250 || plan.Fare.Currency != "EUR" {
		t.Errorf("fare = %+v, want the 250 EUR single", plan.Fare)
	}
}

func TestStatsUseThePacksCurrency(t *testing.T) {
	var stats struct {
		CheapestFare int    `json:"cheapest_fare"`
		Currency     string `json:"currency"`
	}
	getJSON(t, "/api/v2/stats", &stats)
	if stats.CheapestFare != 250 || stats.Currency != "EUR" {
		t.Errorf("stats = %+v", stats)
	}
}

func TestMissingFeaturesAnswerHonestly(t *testing.T) {
	// A city with no bus data serves empty lists, not null.
	var stops struct {
		Count int               `json:"count"`
		Stops []json.RawMessage `json:"stops"`
	}
	getJSON(t, "/api/v2/bus/stops", &stops)
	if stops.Count != 0 || stops.Stops == nil {
		t.Errorf("bus stops = %+v, want an empty list", stops)
	}

	var terminals struct {
		Count     int               `json:"count"`
		Terminals []json.RawMessage `json:"terminals"`
	}
	getJSON(t, "/api/v2/terminals", &terminals)
	if terminals.Count != 0 || terminals.Terminals == nil {
		t.Errorf("terminals = %+v, want an empty list", terminals)
	}

	var railStations struct {
		Count    int               `json:"count"`
		Stations []json.RawMessage `json:"stations"`
	}
	getJSON(t, "/api/v2/rail/stations", &railStations)
	if railStations.Count != 0 || railStations.Stations == nil {
		t.Errorf("rail stations = %+v, want an empty list", railStations)
	}

	for target, want := range map[string]int{
		"/api/v2/calendar/month":           fiber.StatusNotFound, // not a Jalali city
		"/api/v2/calendar/year":            fiber.StatusNotFound,
		"/api/v2/lines/blue/schedule":      fiber.StatusNotFound,   // publishes no timetable
		"/api/v2/trip?origin=G-1&dest=R-1": fiber.StatusBadRequest, // not open yet
	} {
		if code, body := get(t, target); code != want {
			t.Errorf("GET %s = %d, want %d: %s", target, code, want, body)
		}
	}
}

func gtfsTable(t *testing.T, feed *zip.Reader, name string) []map[string]string {
	t.Helper()
	f, err := feed.Open(name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		m := map[string]string{}
		for i, col := range rows[0] {
			m[col] = row[i]
		}
		out = append(out, m)
	}
	return out
}

func TestGTFSFeedDescribesThisCity(t *testing.T) {
	code, body := get(t, "/api/v2/gtfs.zip")
	if code != fiber.StatusOK {
		t.Fatalf("gtfs = %d", code)
	}
	feed, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}

	agency := gtfsTable(t, feed, "agency.txt")[0]
	if agency["agency_timezone"] != "Europe/Berlin" || agency["agency_lang"] != "de" ||
		agency["agency_url"] != "https://transit.example.org" || agency["agency_id"] != "testvillemetro" {
		t.Errorf("agency = %v", agency)
	}
	for _, fare := range gtfsTable(t, feed, "fare_attributes.txt") {
		if fare["currency_type"] != "EUR" {
			t.Errorf("fare currency = %v", fare)
		}
	}

	// The last northbound train leaves at 23:50 and rides 16 minutes: past midnight
	// a GTFS service day keeps counting.
	var past bool
	for _, st := range gtfsTable(t, feed, "stop_times.txt") {
		if strings.HasPrefix(st["arrival_time"], "24:") {
			past = true
		}
		if strings.HasPrefix(st["arrival_time"], "00:") {
			t.Errorf("stop time wrapped midnight: %v", st)
		}
	}
	if !past {
		t.Error("no stop time past 24:00; the 23:50 train should arrive after midnight")
	}

	for _, f := range feed.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()
		if m := foreign.Find(content); m != nil {
			t.Errorf("%s leaks %q", f.Name, m)
		}
	}

	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/gtfs.zip", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get(fiber.HeaderContentDisposition); !strings.Contains(got, "testville-transport-gtfs.zip") {
		t.Errorf("content disposition = %q", got)
	}
}

func TestUpstreamQueriesUseThePacksBox(t *testing.T) {
	if got, want := configs.City.OverpassBBox(), "10,20,11,21"; got != want {
		t.Errorf("Overpass box = %q, want %q", got, want)
	}
	if got, want := configs.City.NominatimViewbox(), "20,11,21,10"; got != want {
		t.Errorf("Nominatim viewbox = %q, want %q", got, want)
	}
}

func TestHistoryIsNamespacedByCity(t *testing.T) {
	if got, want := configs.City.RedisPrefix, "hist:testville:"; got != want {
		t.Errorf("redis prefix = %q, want %q", got, want)
	}
}
