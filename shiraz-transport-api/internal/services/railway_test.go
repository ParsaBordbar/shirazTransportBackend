package services

import (
	"testing"

	"shiraztransport/internal/store"
)

func TestRailwayStationSearchFindsNamesAliasesAndEnglish(t *testing.T) {
	cases := []string{
		"راه‌آهن",
		"راه آهن",
		"ایستگاه راه آهن شیراز",
		"ايستگاه راه‌آهن شيراز", // Arabic yeh folds to Persian
		"قطار",
		"Shiraz Railway",
		"Shiraz Train Station",
		"RS-01",
		"rs-01",
	}
	for _, q := range cases {
		resp := SearchRailwayStations(q, 10)
		if resp.Count == 0 || len(resp.Stations) == 0 {
			t.Fatalf("SearchRailwayStations(%q) found nothing", q)
		}
		if resp.Stations[0].ID != "RS-01" {
			t.Errorf("SearchRailwayStations(%q)[0] = %s, want RS-01", q, resp.Stations[0].ID)
		}
		if resp.Query != q || resp.Count != len(resp.Stations) {
			t.Errorf("SearchRailwayStations(%q) = query %q, count %d, %d stations", q, resp.Query, resp.Count, len(resp.Stations))
		}
	}
}

func TestRailwayStationListingAndSearchBounds(t *testing.T) {
	all := SearchRailwayStations("", 0)
	if all.Count != len(store.RailwayStations()) || all.Count == 0 {
		t.Fatalf("listing returned %d stations, store has %d", all.Count, len(store.RailwayStations()))
	}
	if all.Source == "" || all.Notes == nil {
		t.Errorf("listing lost its metadata: %+v", all)
	}
	if one := SearchRailwayStations("", 1); one.Count != 1 || len(one.Stations) != 1 {
		t.Errorf("limit 1 returned %d", one.Count)
	}
	if none := SearchRailwayStations("xyzzy", 10); none.Count != 0 || none.Stations == nil {
		t.Errorf("unknown query returned %+v, want an empty non-nil list", none)
	}
}

func TestRailwayStationLinksMetroAndBus(t *testing.T) {
	resp := SearchRailwayStations("RS-01", 1)
	if len(resp.Stations) == 0 {
		t.Fatal("RS-01 not found")
	}
	station := resp.Stations[0]
	if station.MetroStationID != "L3-08" {
		t.Errorf("RS-01 metro_station_id = %q, want L3-08", station.MetroStationID)
	}
	metro, ok := store.StationByID(station.MetroStationID)
	if !ok || metro.Name != "راه‌آهن" {
		t.Errorf("linked metro station = %+v, %v; want راه‌آهن", metro, ok)
	}
	if station.BusRoutes == nil {
		t.Error("RS-01 has nil bus_routes; empty must marshal as []")
	}
	for _, stopID := range station.BusStopIDs {
		stop, ok := store.BusStopByID(stopID)
		if !ok {
			t.Errorf("RS-01 lists unknown bus stop %s", stopID)
			continue
		}
		for _, routeID := range stop.Routes {
			found := false
			for _, got := range station.BusRoutes {
				if got == routeID {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("RS-01 omits bus route %s serving %s", routeID, stopID)
			}
		}
	}
}

func TestNearbyRailwayStationsAreOrderedAndBounded(t *testing.T) {
	origin, ok := store.RailwayStationByID("RS-01")
	if !ok || !origin.Located() {
		t.Fatal("RS-01 is not located")
	}
	resp := NearbyRailwayStations(origin.Lat, origin.Lon, 0, 10)
	if resp.Count == 0 || resp.Stations[0].Station.ID != origin.ID {
		t.Fatalf("nearest railway station to itself should be itself, got %+v", resp.Stations)
	}
	if resp.Stations[0].DistanceMeters > 1 {
		t.Errorf("distance to itself = %d m", resp.Stations[0].DistanceMeters)
	}
	for i := 1; i < len(resp.Stations); i++ {
		if resp.Stations[i].DistanceMeters < resp.Stations[i-1].DistanceMeters {
			t.Errorf("results not sorted: %d before %d", resp.Stations[i-1].DistanceMeters, resp.Stations[i].DistanceMeters)
		}
	}
	tight := NearbyRailwayStations(origin.Lat, origin.Lon, 300, 100)
	if tight.Count != 1 || tight.Stations[0].Station.ID != origin.ID {
		t.Errorf("radius 300 returned %+v, want only %s", tight.Stations, origin.ID)
	}
	if one := NearbyRailwayStations(origin.Lat, origin.Lon, 0, 1); one.Count != 1 {
		t.Errorf("limit 1 returned %d", one.Count)
	}
	if far := NearbyRailwayStations(origin.Lat+1, origin.Lon+1, 100, 5); far.Count != 0 || far.Stations == nil {
		t.Errorf("radius 100 far away returned %+v, want an empty non-nil list", far)
	}
}

func TestRailwayStationsGeoJSONIsCachedAndFollowsTheStore(t *testing.T) {
	all := RailwayStationsGeoJSON()
	if len(all.Features) != len(store.RailwayStations()) || len(all.Features) == 0 {
		t.Fatalf("%d railway station features for %d stations", len(all.Features), len(store.RailwayStations()))
	}
	for _, f := range all.Features {
		if f.Geometry.Type != "Point" {
			t.Errorf("feature %s has geometry %q", f.ID, f.Geometry.Type)
		}
		if f.Properties["kind"] != "railway_station" {
			t.Errorf("feature %s has kind %v", f.ID, f.Properties["kind"])
		}
		if f.Properties["name"] == "" || f.Properties["bus_routes"] == nil {
			t.Errorf("feature %s is missing properties: %v", f.ID, f.Properties)
		}
		if f.Properties["metro_station_id"] != "L3-08" {
			t.Errorf("feature %s metro_station_id = %v, want L3-08", f.ID, f.Properties["metro_station_id"])
		}
	}
	again := RailwayStationsGeoJSON()
	if &again.Features[0] != &all.Features[0] {
		t.Error("railway station GeoJSON recomputed without a store rebuild")
	}
	if err := store.Build(); err != nil {
		t.Fatal(err)
	}
	rebuilt := RailwayStationsGeoJSON()
	if &rebuilt.Features[0] == &all.Features[0] {
		t.Error("railway station GeoJSON survived a store rebuild")
	}
}
