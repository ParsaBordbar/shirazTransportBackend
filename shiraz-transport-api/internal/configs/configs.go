package configs

import (
	"embed"
	"fmt"
	"os"
	"strconv"
	"strings"

	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"

	"github.com/joho/godotenv"
)

// dataFS embeds every static dataset into the binary. The server no longer
// reads the JSON files from disk at runtime, so it can be deployed as a single
// self-contained binary and started from any working directory.
//
//go:embed *.json
var dataFS embed.FS

// Schedules, one per line. MetroSchedules keeps its name because the legacy
// /schedules dump serves it verbatim as the Line 1 timetable.
var MetroSchedules models.MetroSchedules
var LineTwoSchedules models.MetroSchedules

// ScheduleFor returns the published timetable of a line. A line absent here
// publishes no timetable at all; a line present here may still close on some
// service days (see models.MetroSchedules.ServiceFor).
func ScheduleFor(lineID string) (models.MetroSchedules, bool) {
	switch lineID {
	case "line1":
		return MetroSchedules, true
	case "line2":
		return LineTwoSchedules, true
	}
	return models.MetroSchedules{}, false
}

// TimetabledLines lists the lines that publish a timetable, in line order.
func TimetabledLines() []string { return []string{"line1", "line2"} }

// Station lists, per line.
var LineOneStations models.RichStationsList
var LineTwoStations models.RichStationsList
var LineThreeStations models.RichStationsList
var LineFourStations models.RichStationsList

// StationLists maps every line ID to its embedded station list.
func StationLists() map[string][]models.RichStation {
	return map[string][]models.RichStation{
		"line1": LineOneStations.StationsList,
		"line2": LineTwoStations.StationsList,
		"line3": LineThreeStations.StationsList,
		"line4": LineFourStations.StationsList,
	}
}

// Lines metadata
var MetroLines models.MetroLinesList

// Fares
var MetroFares models.FareList

// Network info
var MetroNetworkInfo models.NetworkInfoWrapper

var BusStops models.BusStopList
var BusRoutes models.BusRouteList
var BusGeometry models.BusGeometryList

// dataset ties an embedded JSON file to the global it populates. Adding a new
// static dataset means adding one row here — nothing else.
type dataset struct {
	file   string
	label  string
	target any
}

func datasets() []dataset {
	return []dataset{
		{"metroSchedule.json", "line 1 schedule", &MetroSchedules},
		{"lineTwoSchedule.json", "line 2 schedule", &LineTwoSchedules},
		{"lineOneStations.json", "line 1 stations", &LineOneStations},
		{"lineTwoStations.json", "line 2 stations", &LineTwoStations},
		{"lineThreeStations.json", "line 3 stations", &LineThreeStations},
		{"lineFourStations.json", "line 4 stations", &LineFourStations},
		{"lines.json", "lines", &MetroLines},
		{"fares.json", "fares", &MetroFares},
		{"networkInfo.json", "network info", &MetroNetworkInfo},
		{"busStops.json", "bus stops", &BusStops},
		{"busRoutes.json", "bus routes", &BusRoutes},
		{"busGeometry.json", "bus geometry", &BusGeometry},
	}
}

// LoadAll loads every embedded dataset. It replaces the six near-identical
// Load* functions, which are kept below as thin wrappers for compatibility.
func LoadAll() error {
	for _, d := range datasets() {
		if err := utils.FSLoader(dataFS, d.file, d.target); err != nil {
			return fmt.Errorf("%s: %w", d.label, err)
		}
	}
	return validateSchedules()
}

// validateSchedules refuses a timetable that would expand into nothing or
// into an infinite loop: a line that lists stations must say how often its
// trains run.
func validateSchedules() error {
	for _, id := range TimetabledLines() {
		sched, _ := ScheduleFor(id)
		if sched.HeadwayMinutes <= 0 && (sched.ServiceFor(false) || sched.ServiceFor(true)) {
			return fmt.Errorf("%s schedule: headway_minutes must be positive", id)
		}
	}
	return nil
}

// DataFS exposes the embedded dataset filesystem (read-only).
func DataFS() embed.FS { return dataFS }

func loadOne(file string, target any) error { return utils.FSLoader(dataFS, file, target) }

func LoadSchedule() error        { return loadOne("metroSchedule.json", &MetroSchedules) }
func LoadLineTwoSchedule() error { return loadOne("lineTwoSchedule.json", &LineTwoSchedules) }
func LoadLineOneStations() error { return loadOne("lineOneStations.json", &LineOneStations) }
func LoadLineTwoStations() error { return loadOne("lineTwoStations.json", &LineTwoStations) }
func LoadLines() error           { return loadOne("lines.json", &MetroLines) }
func LoadFares() error           { return loadOne("fares.json", &MetroFares) }
func LoadNetworkInfo() error     { return loadOne("networkInfo.json", &MetroNetworkInfo) }

type EnvConfig struct {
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
