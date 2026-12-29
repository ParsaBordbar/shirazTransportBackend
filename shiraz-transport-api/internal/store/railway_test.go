package store

import (
	"strings"
	"testing"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
)

func TestRailwayIndexAgreesWithDataset(t *testing.T) {
	stations := RailwayStations()
	if len(stations) == 0 {
		t.Fatal("no railway stations indexed; Shiraz has the mainline railway station")
	}
	for _, rail := range stations {
		got, ok := RailwayStationByID(rail.ID)
		if !ok || got.ID != rail.ID || got.Name != rail.Name {
			t.Errorf("RailwayStationByID(%q) = %+v, %v", rail.ID, got, ok)
		}
		for _, spelling := range append([]string{rail.ID, rail.Name, rail.NameEn}, rail.Aliases...) {
			if spelling == "" {
				continue
			}
			resolved, ok := RailwayStationByName(spelling)
			if !ok || resolved.ID != rail.ID {
				t.Errorf("RailwayStationByName(%q) = %q, %v; want %s", spelling, resolved.ID, ok, rail.ID)
			}
		}
		if !rail.Located() {
			t.Errorf("railway station %s (%s) is unlocated", rail.ID, rail.Name)
		} else if !configs.City.Contains(rail.Lat, rail.Lon) {
			t.Errorf("railway station %s (%s) is outside the city bounds: %.5f,%.5f", rail.ID, rail.Name, rail.Lat, rail.Lon)
		}
		if rail.OSMType == "" || rail.OSMID == 0 {
			t.Errorf("railway station %s (%s) carries no OSM source", rail.ID, rail.Name)
		}
		if rail.MetroStationID != "" {
			if _, ok := StationByID(rail.MetroStationID); !ok {
				t.Errorf("railway station %s links to unknown metro station %q", rail.ID, rail.MetroStationID)
			}
		}
		if rail.BusRoutes == nil {
			t.Errorf("railway station %s has nil bus_routes; empty must marshal as []", rail.ID)
		}
		for _, stopID := range rail.BusStopIDs {
			stop, ok := BusStopByID(stopID)
			if !ok {
				t.Errorf("railway station %s lists unknown bus stop %s", rail.ID, stopID)
				continue
			}
			for _, routeID := range stop.Routes {
				if !contains(rail.BusRoutes, routeID) {
					t.Errorf("railway station %s serves stop %s but omits its route %s", rail.ID, stopID, routeID)
				}
			}
		}
	}
	if got, ok := RailwayStationByName("ایستگاه راه آهن شیراز"); !ok || got.ID != "RS-01" {
		t.Errorf("ایستگاه راه آهن شیراز resolved to %q, %v; want RS-01", got.ID, ok)
	}
	if got, ok := RailwayStationByName("راه‌آهن"); !ok || got.ID != "RS-01" {
		t.Errorf("راه‌آهن resolved to %q, %v; want RS-01", got.ID, ok)
	}
	if got, ok := RailwayStationByName("Shiraz Railway Station"); !ok || got.ID != "RS-01" {
		t.Errorf("Shiraz Railway Station resolved to %q, %v; want RS-01", got.ID, ok)
	}
	if got, ok := RailwayStationByID("RS-01"); !ok || got.MetroStationID != "L3-08" {
		t.Errorf("RS-01 = %+v, %v; want metro link L3-08", got, ok)
	}
}

func TestRailwayStationKeyFoldsVariants(t *testing.T) {
	pairs := [][2]string{
		{"راه‌آهن شیراز", "راه آهن شیراز"},
		{"ایستگاه راه‌آهن شیراز", "ايستگاه راه آهن شيراز"},
		{"راه‌آهن", "راهآهن"},
		{"Shiraz Railway Station", "shiraz  railway  station"},
	}
	for _, p := range pairs {
		if RailwayStationKey(p[0]) != RailwayStationKey(p[1]) {
			t.Errorf("RailwayStationKey(%q) = %q, RailwayStationKey(%q) = %q; want equal",
				p[0], RailwayStationKey(p[0]), p[1], RailwayStationKey(p[1]))
		}
	}
}

func TestBuildCatchesRailwayStationMistakes(t *testing.T) {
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
	first := func() *models.RailwayStation {
		return &configs.RailStations.Stations[0]
	}

	cases := []struct {
		name  string
		edit  func()
		wants string
	}{
		{"empty id", func() { first().ID = "" }, "empty id"},
		{"empty name", func() { first().Name = "" }, "empty name"},
		{"duplicate id", func() {
			dup := *first()
			configs.RailStations.Stations = append(configs.RailStations.Stations, dup)
		}, "duplicate railway station id"},
		{"no coordinates", func() { first().Lat, first().Lon = 0, 0 }, "no coordinates"},
		{"one coordinate", func() { first().Lon = 0 }, "one coordinate"},
		{"outside bounds", func() { first().Lat = 35 }, "outside"},
		{"unknown osm type", func() { first().OSMType = "point" }, "osm_type"},
		{"osm id without type", func() { first().OSMType = "" }, "osm_type"},
		{"osm type without id", func() { first().OSMID = 0 }, "osm_id"},
		{"unknown metro station", func() { first().MetroStationID = "L9-99" }, "unknown metro station"},
		{"unknown bus stop", func() { first().BusStopIDs = []string{"BS-9999"} }, "unknown bus stop"},
		{"duplicate bus stop", func() { first().BusStopIDs = []string{"BS-089", "BS-089"} }, "twice"},
		{"empty alias", func() { first().Aliases = append(first().Aliases, "   ") }, "folds to nothing"},
		{"colliding station name", func() {
			dup := *first()
			dup.ID = "RS-02"
			configs.RailStations.Stations = append(configs.RailStations.Stations, dup)
		}, "both answer to"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			load(t)
			tc.edit()
			err := Build()
			if err == nil {
				t.Fatal("loaded a broken railway station dataset")
			}
			if !strings.Contains(err.Error(), tc.wants) {
				t.Errorf("error %q does not mention %q", err, tc.wants)
			}
		})
	}
}
