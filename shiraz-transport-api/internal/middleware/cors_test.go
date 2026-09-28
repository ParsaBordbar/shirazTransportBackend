package middleware

import (
	"strings"
	"testing"
)

func TestIsLocalhostOrigin(t *testing.T) {
	local := []string{
		"http://localhost:3000",
		"http://localhost:5173",
		"https://localhost:8443",
		"http://localhost",
		"http://127.0.0.1:8080",
		"http://[::1]:5173",
		"http://0.0.0.0:8080",
		"http://app.localhost:3000",
		"HTTP://LOCALHOST:3000",
	}
	for _, o := range local {
		if !isLocalhostOrigin(o) {
			t.Errorf("isLocalhostOrigin(%q) = false, want true", o)
		}
	}

	remote := []string{
		"https://shiraz-transport-api.onrender.com",
		"http://evil.com",
		"http://localhost.evil.com",
		"http://notlocalhost",
		"file://",
		"null",
		"",
	}
	for _, o := range remote {
		if isLocalhostOrigin(o) {
			t.Errorf("isLocalhostOrigin(%q) = true, want false", o)
		}
	}
}

func TestCORSConfigWildcard(t *testing.T) {
	for _, in := range []string{"", "*"} {
		cfg := corsConfig(in)
		if cfg.AllowOrigins != "*" {
			t.Errorf("corsConfig(%q).AllowOrigins = %q, want %q", in, cfg.AllowOrigins, "*")
		}
		if cfg.AllowOriginsFunc != nil {
			t.Errorf("corsConfig(%q) set AllowOriginsFunc alongside a wildcard", in)
		}
	}
}

func TestCORSConfigRestrictedStillAllowsLocalhost(t *testing.T) {
	cfg := corsConfig("https://metro.example.com, https://www.metro.example.com")

	if cfg.AllowOrigins != "" {
		t.Fatalf("AllowOrigins = %q, want empty so Fiber does not warn about a double definition", cfg.AllowOrigins)
	}
	if cfg.AllowOriginsFunc == nil {
		t.Fatal("AllowOriginsFunc is nil; restricted origins must be matched by the func")
	}

	allowed := []string{
		"https://metro.example.com",
		"https://www.metro.example.com",
		"http://localhost:5173",
		"http://127.0.0.1:3000",
	}
	for _, o := range allowed {
		if !cfg.AllowOriginsFunc(o) {
			t.Errorf("AllowOriginsFunc(%q) = false, want true", o)
		}
	}

	if cfg.AllowOriginsFunc("https://evil.com") {
		t.Error("AllowOriginsFunc(https://evil.com) = true, want false")
	}
}

func TestCORSConfigHeaders(t *testing.T) {
	cfg := corsConfig("*")
	if cfg.AllowMethods != "GET,HEAD,OPTIONS,POST,DELETE" {
		t.Errorf("AllowMethods = %q; a browser preflight for a history write would fail", cfg.AllowMethods)
	}
	if !strings.Contains(cfg.AllowHeaders, "X-History-Token") {
		t.Errorf("AllowHeaders = %q; the history token header would be stripped by preflight", cfg.AllowHeaders)
	}
	if cfg.ExposeHeaders == "" {
		t.Error("ExposeHeaders is empty; X-Request-Id would be hidden from JS")
	}
}

func TestIsLivePath(t *testing.T) {
	live := []string{
		"/api/v2/health",
		"/api/v2/stations/osm",
		"/api/v2/stations/nearby",
		"/api/v2/osm/overpass/stations",
		"/api/v2/schedules/next",
	}
	for _, p := range live {
		if !isLivePath(p) {
			t.Errorf("isLivePath(%q) = false; it would be cached for the full static max-age", p)
		}
	}

	static := []string{"/api/v2/lines", "/api/v2/stations/all", "/api/v2/fares", "/api/v2/trip"}
	for _, p := range static {
		if isLivePath(p) {
			t.Errorf("isLivePath(%q) = true, want false", p)
		}
	}
}
