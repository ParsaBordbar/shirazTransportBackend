package services

import (
	"slices"
	"testing"

	"shiraztransport/internal/store"
)

func TestTerminalSearchFindsNamesAliasesAndEnglish(t *testing.T) {
	cases := []struct {
		query  string
		wantID string
	}{
		{"مدرس", "TM-01"},
		{"کاراندیش", "TM-02"},
		{"پایانه مدرس", "TM-01"},
		{"ترمینال کاراندیش", "TM-02"},
		{"ترمينال کاراندیش", "TM-02"}, // Arabic yeh folds to Persian
		{"Modarres", "TM-01"},
		{"Karandish", "TM-02"},
		{"TM-01", "TM-01"},
		{"tm-02", "TM-02"},
	}
	for _, tc := range cases {
		resp := SearchTerminals(tc.query, 10)
		if resp.Count == 0 || len(resp.Terminals) == 0 {
			t.Fatalf("SearchTerminals(%q) found nothing", tc.query)
		}
		if resp.Terminals[0].ID != tc.wantID {
			t.Errorf("SearchTerminals(%q)[0] = %s, want %s", tc.query, resp.Terminals[0].ID, tc.wantID)
		}
		if resp.Query != tc.query || resp.Count != len(resp.Terminals) {
			t.Errorf("SearchTerminals(%q) = query %q, count %d, %d terminals", tc.query, resp.Query, resp.Count, len(resp.Terminals))
		}
	}
}

func TestTerminalListingAndSearchBounds(t *testing.T) {
	all := SearchTerminals("", 0)
	if all.Count != len(store.Terminals()) || all.Count < 2 {
		t.Fatalf("listing returned %d terminals, store has %d", all.Count, len(store.Terminals()))
	}
	if all.Source == "" || all.Notes == nil {
		t.Errorf("listing lost its metadata: %+v", all)
	}
	if one := SearchTerminals("", 1); one.Count != 1 || len(one.Terminals) != 1 {
		t.Errorf("limit 1 returned %d", one.Count)
	}
	if none := SearchTerminals("xyzzy", 10); none.Count != 0 || none.Terminals == nil {
		t.Errorf("unknown query returned %+v, want an empty non-nil list", none)
	}
	if limited := SearchTerminals("ترمینال", 1); limited.Count != 1 {
		t.Errorf("search limit 1 returned %d", limited.Count)
	}
}

func TestTerminalCarriesBusRoutesFromItsStops(t *testing.T) {
	resp := SearchTerminals("کاراندیش", 1)
	if len(resp.Terminals) == 0 {
		t.Fatal("Karandish terminal not found")
	}
	term := resp.Terminals[0]
	if !slices.Contains(term.BusStopIDs, "BS-089") {
		t.Errorf("Karandish bus_stop_ids = %v, want BS-089", term.BusStopIDs)
	}
	stop, ok := store.BusStopByID("BS-089")
	if !ok {
		t.Fatal("BS-089 missing from the bus store")
	}
	for _, routeID := range stop.Routes {
		if !slices.Contains(term.BusRoutes, routeID) {
			t.Errorf("Karandish terminal omits bus route %s serving BS-089", routeID)
		}
	}
	if len(term.BusRoutes) == 0 {
		t.Error("Karandish terminal has no bus routes")
	}
}

func TestNearbyTerminalsAreOrderedAndBounded(t *testing.T) {
	origin, ok := store.TerminalByID("TM-01")
	if !ok || !origin.Located() {
		t.Fatal("TM-01 is not located")
	}
	resp := NearbyTerminals(origin.Lat, origin.Lon, 0, 10)
	if resp.Count == 0 || resp.Terminals[0].Terminal.ID != origin.ID {
		t.Fatalf("nearest terminal to itself should be itself, got %+v", resp.Terminals)
	}
	if resp.Terminals[0].DistanceMeters > 1 {
		t.Errorf("distance to itself = %d m", resp.Terminals[0].DistanceMeters)
	}
	for i := 1; i < len(resp.Terminals); i++ {
		if resp.Terminals[i].DistanceMeters < resp.Terminals[i-1].DistanceMeters {
			t.Errorf("results not sorted: %d before %d", resp.Terminals[i-1].DistanceMeters, resp.Terminals[i].DistanceMeters)
		}
	}
	tight := NearbyTerminals(origin.Lat, origin.Lon, 300, 100)
	if tight.Count != 1 || tight.Terminals[0].Terminal.ID != origin.ID {
		t.Errorf("radius 300 returned %+v, want only %s", tight.Terminals, origin.ID)
	}
	for _, n := range tight.Terminals {
		if n.DistanceMeters > 300 {
			t.Errorf("radius 300 returned %s at %d m", n.Terminal.ID, n.DistanceMeters)
		}
	}
	if one := NearbyTerminals(origin.Lat, origin.Lon, 0, 1); one.Count != 1 {
		t.Errorf("limit 1 returned %d", one.Count)
	}
}

func TestTerminalsGeoJSONIsCachedAndFollowsTheStore(t *testing.T) {
	all := TerminalsGeoJSON()
	if len(all.Features) != len(store.Terminals()) || len(all.Features) == 0 {
		t.Fatalf("%d terminal features for %d terminals", len(all.Features), len(store.Terminals()))
	}
	for _, f := range all.Features {
		if f.Geometry.Type != "Point" {
			t.Errorf("feature %s has geometry %q", f.ID, f.Geometry.Type)
		}
		if f.Properties["kind"] != "terminal" {
			t.Errorf("feature %s has kind %v", f.ID, f.Properties["kind"])
		}
		if f.Properties["name"] == "" || f.Properties["bus_routes"] == nil {
			t.Errorf("feature %s is missing properties: %v", f.ID, f.Properties)
		}
	}
	again := TerminalsGeoJSON()
	if &again.Features[0] != &all.Features[0] {
		t.Error("terminal GeoJSON recomputed without a store rebuild")
	}
	if err := store.Build(); err != nil {
		t.Fatal(err)
	}
	rebuilt := TerminalsGeoJSON()
	if &rebuilt.Features[0] == &all.Features[0] {
		t.Error("terminal GeoJSON survived a store rebuild")
	}
}
