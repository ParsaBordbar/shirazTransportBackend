package services

import (
	"encoding/json"
	"testing"

	"shiraztransport/internal/store"
)

// The caches must be invisible: a cached answer has to equal the one a fresh
// computation produces, and it has to be recomputed after the store is rebuilt.
// These compare against the uncached compute* functions directly, so a drift
// between the two paths fails here rather than silently serving stale data.

func sameJSON(t *testing.T, what string, a, b any) {
	t.Helper()
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if string(ja) != string(jb) {
		t.Errorf("%s: cached value differs from a fresh computation\n cached: %s\n fresh:  %s", what, ja, jb)
	}
}

func TestCachedValuesMatchFreshComputation(t *testing.T) {
	sameJSON(t, "NetworkStatistics", NetworkStatistics(), computeNetworkStatistics())
	sameJSON(t, "NetworkGeoJSON", NetworkGeoJSON(""), computeNetworkGeoJSON(""))
	sameJSON(t, "NetworkGeoJSON(line2)", NetworkGeoJSON("line2"), computeNetworkGeoJSON("line2"))
	sameJSON(t, "StationsGeoJSON", StationsGeoJSON(""), computeStationsGeoJSON(""))
	sameJSON(t, "StationsGeoJSON(line1)", StationsGeoJSON("line1"), computeStationsGeoJSON("line1"))
	sameJSON(t, "TerminalsGeoJSON", TerminalsGeoJSON(), computeTerminalsGeoJSON())
	sameJSON(t, "RailwayStationsGeoJSON", RailwayStationsGeoJSON(), computeRailwayStationsGeoJSON())

	cached, err := PlanTrip("L2-01", "L1-01")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := computeTripPlan("L2-01", "L1-01", TripOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "PlanTrip", cached, fresh)
}

// A second call must return the identical cached plan, not a rebuilt one.
func TestPlanTripIsCachedPerPair(t *testing.T) {
	a, err := PlanTrip("L1-01", "L1-10")
	if err != nil {
		t.Fatal(err)
	}
	b, err := PlanTrip("L1-01", "L1-10")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("PlanTrip returned a freshly built plan on the second call; the memo is not holding")
	}

	// A different pair must not collide with the first.
	c, err := PlanTrip("L1-10", "L1-01")
	if err != nil {
		t.Fatal(err)
	}
	if c.Origin != "L1-10" || c.Destination != "L1-01" {
		t.Errorf("reverse pair returned %s -> %s; the cache key is colliding", c.Origin, c.Destination)
	}
}

// Only resolvable station IDs may become cache keys, or the query string would
// be an unbounded source of them.
func TestPlanTripRejectsUnknownStationsBeforeCaching(t *testing.T) {
	for _, tc := range [][2]string{
		{"NOPE", "L1-01"},
		{"L1-01", "NOPE"},
		{"L1-01", "L1-01"},
	} {
		if _, err := PlanTrip(tc[0], tc[1]); err == nil {
			t.Errorf("PlanTrip(%q, %q) = nil error, want a rejection", tc[0], tc[1])
		}
	}
}

// Rebuilding the store must invalidate everything derived from it.
func TestCachesInvalidateOnRebuild(t *testing.T) {
	before := store.Generation()
	statsBefore := NetworkStatistics()
	searchBefore := SearchStations("zandiyeh", "", 10)

	if err := store.Build(); err != nil {
		t.Fatal(err)
	}
	if store.Generation() == before {
		t.Fatal("store.Build did not advance the generation; caches would never refresh")
	}

	sameJSON(t, "NetworkStatistics after rebuild", NetworkStatistics(), statsBefore)
	sameJSON(t, "SearchStations after rebuild", SearchStations("zandiyeh", "", 10), searchBefore)
	sameJSON(t, "NetworkGeoJSON after rebuild", NetworkGeoJSON(""), computeNetworkGeoJSON(""))
}
