package configs

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"

	"github.com/joho/godotenv"
)

// citiesFS embeds every city pack, so the binary carries its own data and can start
// from any working directory. A pack is one directory under cities/; see
// ADDING_A_CITY.md for the layout.
//
//go:embed cities
var citiesFS embed.FS

// DefaultCity is served when CITY is unset.
const DefaultCity = "shiraz"

// City is the settings of the city this process serves. One process serves one
// city: the store and every cache are process-wide.
var City CityConfig

// The datasets of the loaded city.
var (
	// MetroLines is lines.json. store.Build derives each line's connections.
	MetroLines models.MetroLinesList
	// MetroFares is fares.json; empty when the pack has none.
	MetroFares models.FareList
	// MetroNetworkInfo is network.json, with its timezone taken from city.json.
	MetroNetworkInfo models.NetworkInfoWrapper

	BusStops    models.BusStopList
	BusRoutes   models.BusRouteList
	BusGeometry models.BusGeometryList

	// Terminals is terminals.json; empty when the pack has none.
	Terminals models.TerminalList

	// RailStations is railStations.json; empty when the pack has none.
	RailStations models.RailwayStationList

	stations   map[string][]models.RichStation
	schedules  map[string]models.MetroSchedules
	timetabled []string
)

// StationLists maps every line ID to its station list, as written in the pack.
func StationLists() map[string][]models.RichStation { return stations }

// ScheduleFor returns the published timetable of a line. A line absent here
// publishes no timetable at all; a line present here may still close on some
// service days (see models.MetroSchedules.ServiceFor).
func ScheduleFor(lineID string) (models.MetroSchedules, bool) {
	s, ok := schedules[lineID]
	return s, ok
}

// TimetabledLines lists the lines that publish a timetable, in line order.
func TimetabledLines() []string { return timetabled }

// Cities lists the embedded city packs.
func Cities() ([]string, error) {
	entries, err := fs.ReadDir(citiesFS, "cities")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// LoadAll loads the city named by the CITY variable, or DefaultCity.
func LoadAll() error {
	if Env.City != "" {
		return LoadCity(Env.City)
	}
	return LoadCity(DefaultCity)
}

// LoadCity loads one embedded city pack by name.
func LoadCity(id string) error {
	known, err := Cities()
	if err != nil {
		return err
	}
	if !slices.Contains(known, id) {
		return fmt.Errorf("unknown city %q; this binary carries %s", id, strings.Join(known, ", "))
	}
	sub, err := fs.Sub(citiesFS, "cities/"+id)
	if err != nil {
		return err
	}
	if err := LoadFS(sub); err != nil {
		return fmt.Errorf("city %s: %w", id, err)
	}
	if City.ID != id {
		return fmt.Errorf("city %s: city.json says its id is %q", id, City.ID)
	}
	return nil
}

// LoadFS loads a city pack from any filesystem laid out like cities/<id>/, replacing
// whatever was loaded before. The globals only change once the whole pack is good.
func LoadFS(fsys fs.FS) error {
	city, err := loadCityConfig(fsys)
	if err != nil {
		return err
	}

	var (
		lines        models.MetroLinesList
		fares        models.FareList
		info         models.NetworkInfoWrapper
		stops        models.BusStopList
		route        models.BusRouteList
		shape        models.BusGeometryList
		terminals    models.TerminalList
		railStations models.RailwayStationList
	)
	for _, d := range []struct {
		file     string
		target   any
		optional bool
	}{
		{"lines.json", &lines, false},
		{"network.json", &info, false},
		{"fares.json", &fares, true},
		{"busStops.json", &stops, true},
		{"busRoutes.json", &route, true},
		{"busGeometry.json", &shape, true},
		{"terminals.json", &terminals, true},
		{"railStations.json", &railStations, true},
	} {
		if d.optional && !exists(fsys, d.file) {
			continue
		}
		if err := utils.FSLoader(fsys, d.file, d.target); err != nil {
			return err
		}
	}
	if len(lines.Lines) == 0 {
		return fmt.Errorf("lines.json lists no lines")
	}
	// The GTFS feed requires an agency URL, and has no other source for one.
	if info.Network.Website == "" {
		return fmt.Errorf("network.json: website is required")
	}
	info.Network.Timezone = city.Timezone
	if err := normalizeFares(&fares); err != nil {
		return err
	}
	if stops.Stops == nil {
		stops.Stops = []models.BusStopRecord{}
	}
	if terminals.Terminals == nil {
		terminals.Terminals = []models.Terminal{}
	}
	if terminals.Notes == nil {
		terminals.Notes = []string{}
	}
	if railStations.Stations == nil {
		railStations.Stations = []models.RailwayStation{}
	}
	if railStations.Notes == nil {
		railStations.Notes = []string{}
	}

	lineIDs := make(map[string]bool, len(lines.Lines))
	stationsByLine := make(map[string][]models.RichStation, len(lines.Lines))
	tables := map[string]models.MetroSchedules{}
	var withTable []string
	for _, l := range lines.Lines {
		if lineIDs[l.ID] {
			return fmt.Errorf("lines.json lists %q twice", l.ID)
		}
		lineIDs[l.ID] = true

		var list models.RichStationsList
		if err := utils.FSLoader(fsys, "stations/"+l.ID+".json", &list); err != nil {
			return err
		}
		stationsByLine[l.ID] = list.StationsList

		file := "schedules/" + l.ID + ".json"
		if !exists(fsys, file) {
			continue
		}
		var sched models.MetroSchedules
		if err := utils.FSLoader(fsys, file, &sched); err != nil {
			return err
		}
		if err := validateSchedule(l.ID, sched); err != nil {
			return err
		}
		tables[l.ID] = sched
		withTable = append(withTable, l.ID)
	}
	if err := refuseStrays(fsys, lineIDs); err != nil {
		return err
	}

	City, MetroLines, MetroFares, MetroNetworkInfo = city, lines, fares, info
	BusStops, BusRoutes, BusGeometry = stops, route, shape
	Terminals = terminals
	RailStations = railStations
	stations, schedules, timetabled = stationsByLine, tables, withTable
	return nil
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
}

// refuseStrays rejects a station or schedule file no line claims, which is almost
// always a line ID misspelt in one place and would otherwise be silently ignored.
func refuseStrays(fsys fs.FS, lineIDs map[string]bool) error {
	for _, dir := range []string{"stations", "schedules"} {
		entries, err := fs.ReadDir(fsys, dir)
		if err != nil {
			continue // a pack with no schedules has no such directory
		}
		for _, e := range entries {
			if id, ok := strings.CutSuffix(e.Name(), ".json"); !ok || !lineIDs[id] {
				return fmt.Errorf("%s/%s does not belong to any line in lines.json", dir, e.Name())
			}
		}
	}
	return nil
}

// normalizeFares gives every product its price in the pack's currency. Iranian
// packs write price_irr and price_toman, which /fares has always served; others
// write price alone.
func normalizeFares(f *models.FareList) error {
	if f.Fares == nil {
		f.Fares = []models.Fare{}
	}
	if len(f.Fares) > 0 && f.Currency == "" {
		return fmt.Errorf("fares.json: currency is required")
	}
	for i := range f.Fares {
		if f.Fares[i].PriceIRR != nil {
			f.Fares[i].Price = *f.Fares[i].PriceIRR
		}
	}
	return nil
}

// validateSchedule refuses a timetable that would expand into nothing or into an
// infinite loop. A last train before the first is refused too: departures are
// generated within one day, so a service running past midnight would come out empty
// rather than wrong, and the rider would be told the line is not running.
func validateSchedule(lineID string, sched models.MetroSchedules) error {
	if sched.HeadwayMinutes <= 0 && (sched.ServiceFor(false) || sched.ServiceFor(true)) {
		return fmt.Errorf("%s schedule: headway_minutes must be positive", lineID)
	}
	for _, table := range []map[string]models.TimeRange{
		sched.ScheduleTimesForward, sched.ScheduleTimesBackward,
		sched.ScheduleTimesHolidayForward, sched.ScheduleTimesHolidayBackward,
	} {
		for name, tr := range table {
			start, err := time.Parse("15:04", tr.Start)
			if err != nil {
				return fmt.Errorf("%s schedule: %s: bad start %q, want HH:MM", lineID, name, tr.Start)
			}
			end, err := time.Parse("15:04", tr.End)
			if err != nil {
				return fmt.Errorf("%s schedule: %s: bad end %q, want HH:MM", lineID, name, tr.End)
			}
			if end.Before(start) {
				return fmt.Errorf("%s schedule: %s: last train %s is before the first %s; service past midnight is not supported", lineID, name, tr.End, tr.Start)
			}
		}
	}
	return nil
}

type EnvConfig struct {
	// City names the embedded city pack to serve (env: CITY). Empty means DefaultCity.
	City string

	// APIBaseURL is the Nominatim base URL (env: OSM_URL).
	APIBaseURL string

	// RedisURL switches on the route-history feature (env: REDIS_URL, e.g.
	// redis://:password@host:6379/0). Empty means history is disabled and the
	// API stays fully stateless. Redis is the only thing the process ever
	// writes to.
	RedisURL string

	// HistorySecret signs history tokens (env: HISTORY_SECRET). Empty means
	// the server generates one on first start and keeps it in Redis, so tokens
	// survive restarts without any configuration. Set it explicitly only when
	// several instances must share a Redis they do not all initialise.
	HistorySecret string

	// HistoryMaxEntries is the ring-buffer depth per token (env:
	// HISTORY_MAX_ENTRIES). Older entries fall off the end.
	HistoryMaxEntries int

	// HistoryTTLDays is how long a token's history survives without being read
	// or written (env: HISTORY_TTL_DAYS). Every access resets the clock.
	HistoryTTLDays int

	Port string

	// PublicHost is the host Swagger advertises (env: PUBLIC_HOST). Empty means
	// "use the host the request came in on".
	PublicHost string

	// RateLimitPerMin caps requests per client IP per minute (env: RATE_LIMIT).
	// 0 disables the limiter.
	RateLimitPerMin int

	// HeavyRateLimitPerMin is the tighter per-IP budget for the endpoints that
	// cost real CPU — trip planning, search, GeoJSON assembly, Overpass reads
	// (env: RATE_LIMIT_HEAVY). Defaults to a quarter of RateLimitPerMin, so a
	// client cannot spend its whole allowance on the most expensive routes.
	HeavyRateLimitPerMin int

	// MaxConcurrent caps requests in flight across the whole process
	// (env: MAX_CONCURRENT). Excess requests are rejected immediately with 503
	// rather than queued, which is what keeps a burst from exhausting memory on
	// a small instance. 0 disables the guard.
	MaxConcurrent int

	// MaxQueryBytes rejects absurdly long query strings before any handler
	// parses them (env: MAX_QUERY_BYTES). 0 disables the check.
	MaxQueryBytes int

	// TrustedProxies lists the peers whose X-Forwarded-For may be believed
	// (env: TRUSTED_PROXIES, comma separated IPs or CIDRs; "*" trusts any peer).
	// Empty means the header is ignored entirely and rate limiting keys on the
	// socket peer. This matters: believing X-Forwarded-For from an untrusted
	// peer lets a single attacker present a fresh client IP on every request and
	// walk straight past the rate limiter.
	TrustedProxies []string

	// TrustedOrigins is the CORS allow-list (env: CORS_ORIGINS, comma separated).
	// Defaults to "*" — this is a public, read-only, open-data API.
	TrustedOrigins string

	// CalendarAPI is the base URL of the public-holiday calendar (env: CALANDER_API).
	CalendarAPI string
}

// TrustAnyProxy reports whether TRUSTED_PROXIES was set to the "*" wildcard,
// meaning "this process is only reachable through a proxy, whatever its
// address". Platforms like Render front the app with a pool of proxy IPs that
// are neither documented nor stable, so an explicit CIDR list is not available.
func (e EnvConfig) TrustAnyProxy() bool {
	return len(e.TrustedProxies) == 1 && e.TrustedProxies[0] == "*"
}

var Env EnvConfig

func LoadEnv() error {
	_ = godotenv.Load()

	Env = EnvConfig{
		City:              getEnv("CITY", ""),
		APIBaseURL:        getEnv("OSM_URL", ""),
		RedisURL:          getEnv("REDIS_URL", ""),
		HistorySecret:     getEnv("HISTORY_SECRET", ""),
		HistoryMaxEntries: max(getEnvInt("HISTORY_MAX_ENTRIES", 50), 1),
		HistoryTTLDays:    max(getEnvInt("HISTORY_TTL_DAYS", 90), 1),
		Port:              getEnv("PORT", "8080"),
		PublicHost:        getEnv("PUBLIC_HOST", ""),
		RateLimitPerMin:   getEnvInt("RATE_LIMIT", 120),
		MaxConcurrent:     getEnvInt("MAX_CONCURRENT", 256),
		MaxQueryBytes:     getEnvInt("MAX_QUERY_BYTES", 1024),
		TrustedProxies:    getEnvList("TRUSTED_PROXIES"),
		TrustedOrigins:    getEnv("CORS_ORIGINS", "*"),
		CalendarAPI:       strings.TrimRight(getEnv("CALANDER_API", ""), "/"),
	}

	// The heavy budget defaults to a quarter of the global one but is never
	// raised above it — a heavy request is also a request, so a larger heavy
	// budget could never be spent and would only be misleading.
	Env.HeavyRateLimitPerMin = min(getEnvInt("RATE_LIMIT_HEAVY", Env.RateLimitPerMin/4), Env.RateLimitPerMin)

	if Env.APIBaseURL == "" {
		return fmt.Errorf("OSM_URL is required")
	}
	// A trailing slash would produce a double slash once the Nominatim path is
	// appended, which some mirrors reject.
	Env.APIBaseURL = strings.TrimRight(Env.APIBaseURL, "/")

	return nil
}

func getEnv(key, defaultVal string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return defaultVal
}

// getEnvList splits a comma-separated variable, dropping empty entries.
func getEnvList(key string) []string {
	raw := getEnv(key, "")
	if raw == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func getEnvInt(key string, defaultVal int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}
