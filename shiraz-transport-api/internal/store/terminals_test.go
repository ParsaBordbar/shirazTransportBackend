package store

import (
	"strings"
	"testing"

	"shiraztransport/internal/configs"
)

func TestTerminalIndexAgreesWithDataset(t *testing.T) {
	terminals := Terminals()
	if len(terminals) < 2 {
		t.Fatalf("only %d terminals indexed; Shiraz has Modarres and Karandish", len(terminals))
	}
	for _, term := range terminals {
		got, ok := TerminalByID(term.ID)
		if !ok || got.ID != term.ID || got.Name != term.Name {
			t.Errorf("TerminalByID(%q) = %+v, %v", term.ID, got, ok)
		}
		for _, spelling := range append([]string{term.Name, term.NameEn}, term.Aliases...) {
			if spelling == "" {
				continue
			}
			resolved, ok := TerminalByName(spelling)
			if !ok || resolved.ID != term.ID {
				t.Errorf("TerminalByName(%q) = %q, %v; want %s", spelling, resolved.ID, ok, term.ID)
			}
		}
		if !term.Located() {
			t.Errorf("terminal %s (%s) is unlocated", term.ID, term.Name)
		} else if !configs.City.Contains(term.Lat, term.Lon) {
			t.Errorf("terminal %s (%s) is outside the city bounds: %.5f,%.5f", term.ID, term.Name, term.Lat, term.Lon)
		}
		if term.OSMType == "" || term.OSMID == 0 {
			t.Errorf("terminal %s (%s) carries no OSM source", term.ID, term.Name)
		}
		for _, stopID := range term.BusStopIDs {
			stop, ok := BusStopByID(stopID)
			if !ok {
				t.Errorf("terminal %s lists unknown bus stop %s", term.ID, stopID)
				continue
			}
			for _, routeID := range stop.Routes {
				if !contains(term.BusRoutes, routeID) {
					t.Errorf("terminal %s serves stop %s but omits its route %s", term.ID, stopID, routeID)
				}
			}
		}
	}
	if got, ok := TerminalByName("ترمینال کاراندیش"); !ok || got.ID != "TM-02" {
		t.Errorf("ترمینال کاراندیش resolved to %q, %v; want TM-02", got.ID, ok)
	}
	if got, ok := TerminalByName("Modarres Terminal"); !ok || got.ID != "TM-01" {
		t.Errorf("Modarres Terminal resolved to %q, %v; want TM-01", got.ID, ok)
	}
}

func TestTerminalKeyFoldsVariants(t *testing.T) {
	pairs := [][2]string{
		{"ترمینال مدرس", "ترمينال مدرس"},
		{"ترمینال کاراندیش", "ترمینالکاراندیش"},
		{"پایانه  مدرس", "پایانه مدرس"},
		{"Modarres Terminal", "modarres terminal"},
	}
	for _, p := range pairs {
		if TerminalKey(p[0]) != TerminalKey(p[1]) {
			t.Errorf("TerminalKey(%q) = %q, TerminalKey(%q) = %q; want equal",
				p[0], TerminalKey(p[0]), p[1], TerminalKey(p[1]))
		}
	}
}

func TestBuildCatchesTerminalMistakes(t *testing.T) {
	t.Cleanup(func() {
		if err := configs.LoadCity(configs.DefaultCity); err != nil {
			t.Fatal(err)
		}
		if err := Build(); err != nil {
			t.Fatal(err)
		}
	})
	load := func(t *testing.T) {
		t.Helper()
		if err := configs.LoadCity(configs.DefaultCity); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name  string
		edit  func()
		wants string
	}{
		{"empty id", func() { configs.Terminals.Terminals[0].ID = "" }, "empty id"},
		{"duplicate id", func() { configs.Terminals.Terminals[1].ID = configs.Terminals.Terminals[0].ID }, "duplicate terminal id"},
		{"no coordinates", func() {
			configs.Terminals.Terminals[0].Lat, configs.Terminals.Terminals[0].Lon = 0, 0
		}, "no coordinates"},
		{"one coordinate", func() { configs.Terminals.Terminals[0].Lon = 0 }, "one coordinate"},
		{"outside bounds", func() { configs.Terminals.Terminals[0].Lat = 35 }, "outside"},
		{"unknown osm type", func() { configs.Terminals.Terminals[0].OSMType = "point" }, "osm_type"},
		{"osm id without type", func() { configs.Terminals.Terminals[0].OSMType = "" }, "osm_type"},
		{"osm type without id", func() { configs.Terminals.Terminals[0].OSMID = 0 }, "osm_id"},
		{"unknown bus stop", func() { configs.Terminals.Terminals[1].BusStopIDs = []string{"BS-9999"} }, "unknown bus stop"},
		{"duplicate bus stop", func() { configs.Terminals.Terminals[1].BusStopIDs = []string{"BS-089", "BS-089"} }, "twice"},
		{"colliding alias", func() {
			configs.Terminals.Terminals[1].Aliases = append(configs.Terminals.Terminals[1].Aliases, configs.Terminals.Terminals[0].Name)
		}, "both answer to"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			load(t)
			tc.edit()
			err := Build()
			if err == nil {
				t.Fatal("loaded a broken terminal dataset")
			}
			if !strings.Contains(err.Error(), tc.wants) {
				t.Errorf("error %q does not mention %q", err, tc.wants)
			}
		})
	}
}
