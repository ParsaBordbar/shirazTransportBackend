// @title           Shiraz Metro API
// @version         2.1
// @description     Open REST API for the Shiraz (Iran) metro network — lines, stations, schedules, fares, trip planning, GeoJSON and OpenStreetMap data. No API key, no database, CORS open to everyone.
// @contact.name    Shiraz Metro API
// @contact.url     https://github.com/ParsaBordbar/shiraz-metro-api
// @contact.email   info@shirazmetro.ir
// @license.name    Open data — station geometry and OSM-derived fields under ODbL
// @host            localhost:8080
// @BasePath        /api/v2
// @schemes         http https

package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"shirazMetro/docs"
	"shirazMetro/internal/configs"
	"shirazMetro/internal/handlers"
	"shirazMetro/internal/middleware"
	"shirazMetro/internal/routes"
	"shirazMetro/internal/services"
	"shirazMetro/internal/store"

	"github.com/gofiber/fiber/v2"
	fiberSwagger "github.com/gofiber/swagger"
)

const banner = `
	*++++++++++++*
     *++++++++++++++++++*
   *++++++++++++++++++++++*
  ++++++++++      *++++++++*
 ++++++++            ++++++++
*+++++++    ++++++    *++++++*
+++++++   +<Shiraz>*   +++++++
+++++++   *+<Metro>+*   *++++++
+++++++   *++<API>+++   +++++++
+++++++    +++++++++   +++++++
++++++++    ++++++    ++++++++
 ++++++++*           ++++++++
  *+++++++++      *++++++++*
   *++++++++++++++++++++++*
     *++++++++++++++++++*
        *++++++++++++*

Shiraz Metro API ` + handlers.Version + `
Docs:   /swagger/
Health: /api/v2/health
`

func main() {
	if err := configs.LoadEnv(); err != nil {
		log.Fatalf("env error: %v", err)
	}

	// One call replaces the six near-identical loaders. The datasets are
	// embedded in the binary, so this no longer depends on the working directory.
	if err := configs.LoadAll(); err != nil {
		log.Fatalf("data error: %v", err)
	}

	// Index the datasets once and validate the invariants the trip planner
	// relies on (unique IDs, contiguous ordering, bidirectional interchanges).
	// Failing here is far better than serving a silently unroutable network.
	if err := store.Build(); err != nil {
		log.Fatalf("dataset error: %v", err)
	}

	// Non-blocking: the listener comes up immediately even if Nominatim is slow.
	services.StartNominatimCache()
	services.StartHolidayCache()

	app := fiber.New(fiberConfig())

	middleware.Register(app, middleware.DefaultOptions())

	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString(banner)
	})

	// Swagger UI — available at /swagger/. The host is filled in per request so
	// "Try it out" works on whatever domain the API is deployed to, instead of
	// always pointing at localhost:8080.
	//
	// docs.SwaggerInfo is process-global mutable state and the handler reads it
	// while rendering doc.json, so the write and the read must not overlap with
	// another request's. Serialising the Swagger route is cheap — it is a
	// documentation endpoint, not a hot path.
	var swaggerMu sync.Mutex
	app.Get("/swagger/*", func(c *fiber.Ctx) error {
		swaggerMu.Lock()
		defer swaggerMu.Unlock()
		docs.SwaggerInfo.Host = swaggerHost(c)
		docs.SwaggerInfo.Schemes = []string{swaggerScheme(c)}
		return fiberSwagger.HandlerDefault(c)
	})

	routes.Register(app)

	// Anything unmatched gets the same JSON error shape as the rest of the API.
	app.Use(handlers.NotFoundHandler)

	go func() {
		log.Print(banner)
		if err := app.Listen(":" + configs.Env.Port); err != nil {
			log.Fatalf("listen error: %v", err)
		}
	}()

	// Free hosting platforms restart containers constantly; draining in-flight
	// requests on SIGTERM avoids handing clients truncated responses.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.ShutdownWithContext(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

// fiberConfig builds the server configuration, including the transport-level
// limits that bound what a single client can make the process allocate.
func fiberConfig() fiber.Config {
	cfg := fiber.Config{
		AppName:               "Shiraz Metro API " + handlers.Version,
		DisableStartupMessage: true,

		// Timeouts bound slow-client attacks: a peer that opens a connection and
		// dribbles a request byte by byte holds a goroutine and its buffers for
		// as long as the server lets it. These caps make that finite.
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,

		// fasthttp defaults to 256k concurrent connections, which on a small
		// instance means the machine dies long before the limit does. The
		// in-flight guard in the middleware stack is the finer control; this is
		// the backstop at the accept loop.
		Concurrency: 4096,

		// The API is read-only, so no request needs a body. Refusing large ones
		// outright removes upload floods as a vector entirely.
		BodyLimit: 4 * 1024,

		// Caps the request line plus headers, so a client cannot force a
		// multi-megabyte per-connection allocation with a header bomb.
		ReadBufferSize: 8 * 1024,
	}

	// Who may be believed about the real client IP. Getting this wrong breaks
	// rate limiting in one direction or the other, so both cases are explicit:
	//
	//   - proxies configured: read X-Forwarded-For, but only when the socket
	//     peer is one of them. A forged header from anyone else is ignored.
	//   - nothing configured: ignore the header entirely and key on the socket
	//     peer. Safe when the app is directly reachable; behind a proxy it
	//     collapses every client onto the proxy's address, which is why
	//     TRUSTED_PROXIES needs setting on such a deployment.
	if len(configs.Env.TrustedProxies) > 0 {
		cfg.ProxyHeader = fiber.HeaderXForwardedFor
		cfg.EnableIPValidation = true
		if !configs.Env.TrustAnyProxy() {
			cfg.EnableTrustedProxyCheck = true
			cfg.TrustedProxies = configs.Env.TrustedProxies
		}
	}

	return cfg
}

// swaggerHost resolves the host Swagger should target: an explicit PUBLIC_HOST
// wins, otherwise the Host header of the incoming request.
func swaggerHost(c *fiber.Ctx) string {
	if configs.Env.PublicHost != "" {
		return configs.Env.PublicHost
	}
	return c.Hostname()
}

func swaggerScheme(c *fiber.Ctx) string {
	if p := c.Protocol(); p == "https" {
		return "https"
	}
	return "http"
}
