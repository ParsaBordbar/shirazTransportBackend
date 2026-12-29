package routes

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	"shiraztransport/internal/services"

	"github.com/gofiber/fiber/v2"
)

// The pre-rendered answers are shared bytes, so serving them compressed must leave
// them intact for the next client, and must decode to what the service computes.
func TestRenderedAnswersSurviveCompression(t *testing.T) {
	cases := map[string]any{
		"/api/v2/geojson":                     services.NetworkGeoJSON(""),
		"/api/v2/geojson?line=line2":          services.NetworkGeoJSON("line2"),
		"/api/v2/lines/line1/geojson":         services.NetworkGeoJSON("line1"),
		"/api/v2/stations/geojson":            services.StationsGeoJSON(""),
		"/api/v2/stations/geojson?line=line1": services.StationsGeoJSON("line1"),
		"/api/v2/bus/geojson":                 services.BusGeoJSON(""),
		"/api/v2/bus/routes/70/geojson":       services.BusGeoJSON("70"),
		"/api/v2/bus/connections":             services.BusMetroConnections(),
		"/api/v2/bus/stops":                   services.SearchBusStops("", 0),
		"/api/v2/terminals":                   services.SearchTerminals("", 0),
		"/api/v2/terminals/geojson":           services.TerminalsGeoJSON(),
		"/api/v2/rail/stations":               services.SearchRailwayStations("", 0),
		"/api/v2/rail/stations/geojson":       services.RailwayStationsGeoJSON(),
	}
	for target, value := range cases {
		want, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}

		for range 2 {
			req := httptest.NewRequest(fiber.MethodGet, target, nil)
			req.Header.Set(fiber.HeaderAcceptEncoding, "gzip")
			resp, err := app.Test(req, -1)
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Header.Get(fiber.HeaderContentType); got != fiber.MIMEApplicationJSON {
				t.Errorf("%s: content type %q", target, got)
			}
			body := resp.Body
			if resp.Header.Get(fiber.HeaderContentEncoding) == "gzip" {
				if body, err = gzip.NewReader(resp.Body); err != nil {
					t.Fatalf("%s: %v", target, err)
				}
			}
			got, err := io.ReadAll(body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s: served bytes differ from a fresh marshal (%d vs %d bytes)", target, len(got), len(want))
			}
		}

		// And uncompressed afterwards, from the same shared bytes.
		if _, got := get(t, target); !bytes.Equal(got, want) {
			t.Errorf("%s: plain answer differs after a compressed one", target)
		}
	}
}
