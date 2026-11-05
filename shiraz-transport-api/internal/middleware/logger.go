package middleware

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/etag"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
)

// Options configures the middleware stack.
type Options struct {
	CORSOrigins     string
	RateLimitPerMin int
	// HeavyRateLimitPerMin is the tighter budget applied to the CPU- and
	// upstream-bound endpoints listed in heavyPrefixes. 0 disables it.
	HeavyRateLimitPerMin int
	// MaxConcurrent caps in-flight requests process-wide. 0 disables the guard.
	MaxConcurrent int
	// MaxQueryBytes bounds the query string. 0 disables the check.
	MaxQueryBytes int
	// StaticMaxAge is how long a client or CDN may cache the static dataset
	// endpoints. The data changes only when the JSON files are redeployed.
	StaticMaxAge time.Duration
}

// DefaultOptions reads the stack configuration from the environment.
func DefaultOptions() Options {
	return Options{
		CORSOrigins:          configs.Env.TrustedOrigins,
		RateLimitPerMin:      configs.Env.RateLimitPerMin,
		HeavyRateLimitPerMin: configs.Env.HeavyRateLimitPerMin,
		MaxConcurrent:        configs.Env.MaxConcurrent,
		MaxQueryBytes:        configs.Env.MaxQueryBytes,
		StaticMaxAge:         1 * time.Hour,
	}
}

// Register installs the full middleware stack, in the order it must run.
//
// Ordering is the whole point under load: everything that can reject a request
// runs before anything that would spend real work on it. The limiters and the
// concurrency guard therefore sit ahead of compression, ETag hashing and the
// handlers, so a flood is refused for the cost of a map lookup rather than a
// full response body.
func Register(app *fiber.App, opts Options) {
	// recover must be outermost: without it a single panic in any handler kills
	// the whole process, which on a free host means a cold restart for everyone.
	app.Use(recover.New())

	app.Use(requestid.New())

	// Logging stays near the top so throttled and rejected requests still show
	// up — during an attack those are exactly the ones worth seeing.
	app.Use(logger.New(logger.Config{
		Format:     "${time} ${status} ${method} ${path} ${latency} ${locals:requestid}\n",
		TimeFormat: "2006-01-02T15:04:05Z07:00",
		TimeZone:   "UTC",
	}))

	// CORS precedes the rejections below so that a 429 or 503 is still readable
	// from a browser instead of surfacing as an opaque CORS failure.
	app.Use(cors.New(corsConfig(opts.CORSOrigins)))

	app.Use(concurrencyGuard(opts.MaxConcurrent))
	app.Use(requestGuard(opts.MaxQueryBytes))

	// Global per-client budget.
	if opts.RateLimitPerMin > 0 {
		app.Use(limiter.New(rateLimitConfig(opts.RateLimitPerMin, nil)))
	}

	// Tighter budget for the endpoints that actually cost something. A client
	// can burn its heavy allowance without touching its global one, but not the
	// other way round.
	if opts.HeavyRateLimitPerMin > 0 {
		app.Use(limiter.New(rateLimitConfig(opts.HeavyRateLimitPerMin, func(c *fiber.Ctx) bool {
			return !isHeavyPath(c.Path())
		})))
	}

	// Responses are JSON and highly compressible — station and GeoJSON payloads
	// shrink by roughly an order of magnitude, which matters on metered free tiers.
	app.Use(compress.New(compress.Config{Level: compress.LevelBestSpeed}))

	// ETag + Cache-Control turn repeat reads of the static datasets into 304s.
	app.Use(cacheControl(opts.StaticMaxAge))
	app.Use(etag.New())
}

// rateLimitConfig builds a per-client limiter. skip marks the requests this
// limiter should ignore; nil means "count everything".
func rateLimitConfig(maxPerMin int, skip func(*fiber.Ctx) bool) limiter.Config {
	return limiter.Config{
		Max:        maxPerMin,
		Expiration: time.Minute,
		Next:       skip,
		// A sliding window, not the default fixed one. A fixed window resets on
		// a wall-clock boundary, so a client that spends its whole budget just
		// before the reset and again just after pushes 2x the nominal rate
		// through in an instant — precisely the burst the limit exists to stop.
		LimiterMiddleware: limiter.SlidingWindow{},
		LimitReached: func(c *fiber.Ctx) error {
			// The limiter already sets Retry-After; the body explains why.
			return c.Status(fiber.StatusTooManyRequests).JSON(models.APIError{
				Error:   "rate limit exceeded — slow down",
				Code:    "rate_limited",
				Details: "at most " + strconv.Itoa(maxPerMin) + " requests per minute; see the Retry-After header",
			})
		},
		KeyGenerator: clientIP,
	}
}

const corsHeaders = "Origin,Content-Type,Accept,X-Requested-With,Authorization,X-History-Token"

const corsExpose = "X-Request-Id,Retry-After,ETag,Content-Length"

func corsConfig(origins string) cors.Config {
	cfg := cors.Config{
		// POST/DELETE advertised so a /history preflight passes; requestGuard refuses them elsewhere.
		AllowMethods:  "GET,HEAD,OPTIONS,POST,DELETE",
		AllowHeaders:  corsHeaders,
		ExposeHeaders: corsExpose,
		MaxAge:        int((12 * time.Hour).Seconds()),
	}

	if origins == "" || origins == "*" {
		cfg.AllowOrigins = "*"
		return cfg
	}

	allowed := make(map[string]bool)
	for o := range strings.SplitSeq(origins, ",") {
		if o = strings.ToLower(strings.TrimSpace(o)); o != "" {
			allowed[o] = true
		}
	}
	cfg.AllowOrigins = ""
	cfg.AllowOriginsFunc = func(origin string) bool {
		return allowed[strings.ToLower(origin)] || isLocalhostOrigin(origin)
	}
	return cfg
}

func isLocalhostOrigin(origin string) bool {
	host := strings.ToLower(origin)
	switch {
	case strings.HasPrefix(host, "http://"):
		host = host[len("http://"):]
	case strings.HasPrefix(host, "https://"):
		host = host[len("https://"):]
	default:
		return false
	}

	if strings.HasPrefix(host, "[") {
		if end := strings.Index(host, "]"); end != -1 {
			host = host[:end+1]
		}
	} else if i := strings.Index(host, ":"); i != -1 {
		host = host[:i]
	}

	switch host {
	case "localhost", "127.0.0.1", "[::1]", "0.0.0.0":
		return true
	}
	return strings.HasSuffix(host, ".localhost")
}

// cacheControl advertises how long a response may be reused. Endpoints backed
// by live upstreams get a short window; the embedded datasets get the full one.
func cacheControl(maxAge time.Duration) fiber.Handler {
	static := "public, max-age=" + seconds(maxAge)
	live := "public, max-age=300"

	return func(c *fiber.Ctx) error {
		if err := c.Next(); err != nil {
			return err
		}
		// A handler-set Cache-Control wins (/trip?depart_at, /history).
		if len(c.Response().Header.Peek(fiber.HeaderCacheControl)) > 0 {
			return nil
		}
		if c.Method() != fiber.MethodGet || c.Response().StatusCode() >= 400 {
			c.Set(fiber.HeaderCacheControl, "no-store")
			return nil
		}
		if isLivePath(c.Path()) {
			c.Set(fiber.HeaderCacheControl, live)
		} else {
			c.Set(fiber.HeaderCacheControl, static)
		}
		return nil
	}
}

// livePrefixes are the paths whose answers depend on upstream services or the
// current wall clock, so they must not be cached as long as the static data.
var livePrefixes = []string{
	"/api/v2/health",
	"/api/v2/stations/osm",
	"/api/v2/stations/nearby",
	"/api/v2/osm/",
	"/api/v2/schedules/next",
	"/api/v2/schedules/calculate", // resolves today's timetable from the calendar
	"/api/v2/calendar/",
}

func isLivePath(path string) bool {
	path = strings.ToLower(path) // routing ignores case; see isHeavyPath
	for _, p := range livePrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func seconds(d time.Duration) string {
	n := int64(d.Seconds())
	if n < 0 {
		n = 0
	}
	return strconv.FormatInt(n, 10)
}

// clientIP is the rate-limiting key.
//
// It deliberately does NOT read X-Forwarded-For itself. That header is
// attacker-controlled: any client can send one, so trusting it unconditionally
// hands every attacker an unlimited supply of rate-limit keys — a fresh forged
// IP per request means the limiter never fires, and its key map grows without
// bound as a bonus. Whether the header may be believed depends on who the
// socket peer is, which only the app knows, so the decision belongs to
// fiber.Config (ProxyHeader + EnableTrustedProxyCheck + TrustedProxies, wired
// up in cmd/main.go from TRUSTED_PROXIES). c.IP() then returns the forwarded
// address when the peer is a trusted proxy and the socket peer otherwise.
//
// The result is cloned because the limiter keeps it as a map key, and a forwarded
// address is a substring of a header buffer reused by the next request: left
// alone, entries would change key underneath the limiter and budgets would land
// on the wrong client.
func clientIP(c *fiber.Ctx) string {
	if ip := c.IP(); ip != "" {
		return strings.Clone(ip)
	}
	// A missing or unparsable address must not collapse every client onto one
	// shared key; charge it to a single bucket of its own instead.
	return "unknown"
}
