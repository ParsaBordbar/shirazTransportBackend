package middleware

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestIsHeavyPath(t *testing.T) {
	heavy := []string{
		"/api/v2/trip?origin=L1-01&dest=L2-05",
		"/api/v2/bus/trip?from=BS-001&to=BS-020",
		"/api/v2/bus/stops/nearby?lat=29.61&lon=52.53",
		"/api/v2/terminals/search?q=x",
		"/api/v2/terminals/nearby?lat=29.61&lon=52.53",
		"/api/v2/terminals/geojson",
		"/api/v2/rail/stations/search?q=x",
		"/api/v2/rail/stations/nearby?lat=29.61&lon=52.53",
		"/api/v2/rail/stations/geojson",
		"/api/v2/bus/geojson",
		"/api/v2/bus/routes/70/geojson",
		"/api/v2/geojson",
		"/api/v2/stations/search",
		"/api/v2/stations/nearby",
		"/api/v2/stations/geojson",
		"/api/v2/stations/osm",
		"/api/v2/stations/osm/status",
		"/api/v2/schedules/calculate",
		"/api/v2/osm/overpass/stations",
		"/api/v2/lines/line1/geojson",
		"/api/v2/history",
		"/api/v2/history/token",
		"/swagger/index.html",
	}
	for _, p := range heavy {
		if !isHeavyPath(p) {
			t.Errorf("isHeavyPath(%q) = false; it would only be billed against the global budget", p)
		}
	}

	cheap := []string{
		"/api/v2/health",
		"/api/v2/info",
		"/api/v2/lines",
		"/api/v2/lines/line1",
		"/api/v2/stations/all",
		"/api/v2/stations/L1-01",
		"/api/v2/terminals",
		"/api/v2/terminals/TM-01",
		"/api/v2/rail/stations",
		"/api/v2/rail/stations/RS-01",
		"/api/v2/fares",
		"/api/v2/schedules",
	}
	for _, p := range cheap {
		if isHeavyPath(p) {
			t.Errorf("isHeavyPath(%q) = true; cheap routes must not spend the heavy budget", p)
		}
	}
}

func TestRequestGuardRejectsWrites(t *testing.T) {
	app := fiber.New()
	app.Use(requestGuard(1024))
	app.All("/x", func(c *fiber.Ctx) error { return c.SendString("reached") })

	for _, method := range []string{fiber.MethodPost, fiber.MethodPut, fiber.MethodDelete, fiber.MethodPatch} {
		resp, err := app.Test(httptest.NewRequest(method, "/x", nil), -1)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		resp.Body.Close()
		if resp.StatusCode != fiber.StatusMethodNotAllowed {
			t.Errorf("%s /x = %d, want 405", method, resp.StatusCode)
		}
	}

	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/x", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("GET /x = %d, want 200 — reads must still pass", resp.StatusCode)
	}
}

func TestRequestGuardAllowsHistoryWritesOnly(t *testing.T) {
	app := fiber.New()
	app.Use(requestGuard(1024))
	app.All("/*", func(c *fiber.Ctx) error { return c.SendString("reached") })

	try := func(method, path string) int {
		t.Helper()
		resp, err := app.Test(httptest.NewRequest(method, path, nil), -1)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	for _, path := range []string{"/api/v2/history", "/api/v2/history/token"} {
		if got := try(fiber.MethodPost, path); got != fiber.StatusOK {
			t.Errorf("POST %s = %d, want 200", path, got)
		}
	}
	if got := try(fiber.MethodDelete, "/api/v2/history"); got != fiber.StatusOK {
		t.Errorf("DELETE /api/v2/history = %d, want 200", got)
	}
	for _, method := range []string{fiber.MethodPut, fiber.MethodPatch} {
		if got := try(method, "/api/v2/history"); got != fiber.StatusMethodNotAllowed {
			t.Errorf("%s /api/v2/history = %d, want 405", method, got)
		}
	}
	for _, path := range []string{"/api/v2/trip", "/api/v2/historyx", "/api/v2/stations/all"} {
		if got := try(fiber.MethodPost, path); got != fiber.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want 405 — writes must stay confined to /history", path, got)
		}
	}
}

func TestRequestGuardRejectsOversizedQuery(t *testing.T) {
	app := fiber.New()
	app.Use(requestGuard(64))
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("reached") })

	long := "/x?q="
	for range 200 {
		long += "a"
	}
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, long, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != fiber.StatusRequestURITooLong {
		t.Errorf("oversized query = %d, want 414", resp.StatusCode)
	}

	resp, err = app.Test(httptest.NewRequest(fiber.MethodGet, "/x?q=short", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("short query = %d, want 200", resp.StatusCode)
	}
}

func TestConcurrencyGuardRejectsBeyondCapacity(t *testing.T) {
	const capacity = 2

	release := make(chan struct{})
	entered := make(chan struct{}, capacity)

	app := fiber.New()
	app.Use(concurrencyGuard(capacity))
	app.Get("/x", func(c *fiber.Ctx) error {
		entered <- struct{}{}
		<-release
		return c.SendString("ok")
	})

	// Saturate the guard and keep those requests parked inside the handler.
	var wg sync.WaitGroup
	for range capacity {
		wg.Go(func() {
			resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/x", nil), -1)
			if err == nil {
				resp.Body.Close()
			}
		})
	}
	for range capacity {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("handlers never entered; the guard rejected requests it had room for")
		}
	}

	// One more must be shed immediately rather than queued behind the others.
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/x", nil), -1)
	if err != nil {
		close(release)
		t.Fatal(err)
	}
	status := resp.StatusCode
	retryAfter := resp.Header.Get(fiber.HeaderRetryAfter)
	resp.Body.Close()

	close(release)
	wg.Wait()

	if status != fiber.StatusServiceUnavailable {
		t.Errorf("request over capacity = %d, want 503", status)
	}
	if retryAfter == "" {
		t.Error("503 carried no Retry-After; clients have nothing to back off on")
	}

	// Capacity must be returned once the parked requests finish, otherwise the
	// guard leaks slots and the API strangles itself over time.
	resp, err = app.Test(httptest.NewRequest(fiber.MethodGet, "/x", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("after the burst drained, GET /x = %d, want 200 — slots are not being released", resp.StatusCode)
	}
}

// A forged X-Forwarded-For must not mint a fresh rate-limit key. Before the key
// generator was changed to defer to fiber's trusted-proxy handling, every
// request below carried a different client IP as far as the limiter was
// concerned, so the limit never fired no matter how many requests arrived.
func TestSpoofedForwardedForCannotBypassRateLimit(t *testing.T) {
	const maxPerMin = 5

	// fiber.New() with no ProxyHeader configured: X-Forwarded-For is untrusted.
	app := fiber.New()
	Register(app, Options{
		CORSOrigins:     "*",
		RateLimitPerMin: maxPerMin,
		StaticMaxAge:    time.Hour,
	})
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	var limited bool
	for i := range maxPerMin * 3 {
		req := httptest.NewRequest(fiber.MethodGet, "/x", nil)
		// A different forged client on every single request.
		req.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i%250+1))
		req.Header.Set("X-Real-IP", "198.51.100."+strconv.Itoa(i%250+1))

		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		status := resp.StatusCode
		resp.Body.Close()

		if status == fiber.StatusTooManyRequests {
			limited = true
			break
		}
	}

	if !limited {
		t.Error("rotating X-Forwarded-For never tripped the rate limiter — a single client can spoof unlimited keys")
	}
}

// The mirror image: when the deployment does declare a trusted proxy, the
// forwarded address must be honoured, or every client behind that proxy would
// share one bucket and throttle each other.
func TestForwardedForIsHonouredForATrustedProxy(t *testing.T) {
	const maxPerMin = 3

	// app.Test drives an in-memory connection whose peer address is 0.0.0.0,
	// so that is the "proxy" this deployment declares as trusted.
	app := fiber.New(fiber.Config{
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"0.0.0.0"},
	})
	Register(app, Options{
		CORSOrigins:     "*",
		RateLimitPerMin: maxPerMin,
		StaticMaxAge:    time.Hour,
	})
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	// One client burns its whole budget.
	for range maxPerMin {
		req := httptest.NewRequest(fiber.MethodGet, "/x", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	// A different client behind the same proxy must be unaffected.
	req := httptest.NewRequest(fiber.MethodGet, "/x", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.8")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("second client behind the trusted proxy = %d, want 200 — clients are sharing a bucket", resp.StatusCode)
	}
}

func TestHeavyLimitIsSpentBeforeTheGlobalOne(t *testing.T) {
	app := fiber.New()
	Register(app, Options{
		CORSOrigins:          "*",
		RateLimitPerMin:      100,
		HeavyRateLimitPerMin: 3,
		StaticMaxAge:         time.Hour,
	})
	app.Get("/api/v2/trip", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/api/v2/health", func(c *fiber.Ctx) error { return c.SendString("ok") })

	var heavyLimited bool
	for range 10 {
		resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/trip", nil), -1)
		if err != nil {
			t.Fatal(err)
		}
		status := resp.StatusCode
		resp.Body.Close()
		if status == fiber.StatusTooManyRequests {
			heavyLimited = true
			break
		}
	}
	if !heavyLimited {
		t.Fatal("/api/v2/trip never hit the heavy limit of 3/min")
	}

	// The cheap endpoint still has its global budget left.
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/v2/health", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("GET /api/v2/health = %d, want 200 — the heavy limit must not throttle cheap routes", resp.StatusCode)
	}
}

// Fiber routes case-insensitively, so a differently capitalised path reaches the
// same handler and must be billed and cached the same way.
func TestPathClassificationIgnoresCase(t *testing.T) {
	if !isHeavyPath("/API/v2/TRIP") {
		t.Error("/API/v2/TRIP escaped the heavy budget")
	}
	if !isHeavyPath("/api/v2/lines/line1/GEOJSON") {
		t.Error("/api/v2/lines/line1/GEOJSON escaped the heavy budget")
	}
	if !isLivePath("/API/V2/calendar/today") {
		t.Error("/API/V2/calendar/today was classed as static")
	}
	if !isWritablePath("/API/V2/HISTORY") {
		t.Error("/API/V2/HISTORY reaches the history handler but was refused as read-only")
	}
}

// A proxy pools its upstream connections, so one client's requests arrive over
// different connections, each with its own header buffer. The limiter keeps its key
// past the request, so a key aliasing one of those buffers stops matching as soon
// as the client turns up on another: it gets a fresh budget every time.
func TestForwardedClientKeepsItsBudgetAcrossProxyConnections(t *testing.T) {
	const maxPerMin = 4

	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		ProxyHeader:           fiber.HeaderXForwardedFor,
		EnableIPValidation:    true,
	})
	Register(app, Options{CORSOrigins: "*", RateLimitPerMin: maxPerMin, StaticMaxAge: time.Hour})
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go app.Listener(ln) //nolint:errcheck // ended by Shutdown below
	defer app.Shutdown()

	clients := []string{"203.0.113.11", "203.0.113.12", "203.0.113.13"}
	conns := make([]*http.Client, len(clients))
	for i := range conns {
		conns[i] = &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1}}
	}
	send := func(conn *http.Client, ip string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/x", nil)
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := conn.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}

	// Every round moves each client to a different connection.
	for round := range maxPerMin {
		for i, ip := range clients {
			if got := send(conns[(i+round)%len(conns)], ip); got != fiber.StatusOK {
				t.Fatalf("round %d, client %s = %d, want 200: budget spent by someone else", round, ip, got)
			}
		}
	}
	for i, ip := range clients {
		if got := send(conns[(i+maxPerMin)%len(conns)], ip); got != fiber.StatusTooManyRequests {
			t.Errorf("client %s past its budget = %d, want 429", ip, got)
		}
	}
}
