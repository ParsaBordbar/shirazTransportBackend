package services

import (
	"os"
	"testing"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/store"
)

func TestMain(m *testing.M) {
	os.Setenv("OSM_URL", "https://nominatim.openstreetmap.org")
	if err := configs.LoadEnv(); err != nil {
		panic("configs.LoadEnv: " + err.Error())
	}
	if err := configs.LoadAll(); err != nil {
		panic("configs.LoadAll: " + err.Error())
	}
	if err := store.Build(); err != nil {
		panic("store.Build: " + err.Error())
	}
	os.Exit(m.Run())
}

func BenchmarkSearchStations(b *testing.B) {
	for b.Loop() {
		SearchStations("zandiyeh", "", 10)
	}
}

func BenchmarkSearchStationsPersian(b *testing.B) {
	for b.Loop() {
		SearchStations("امام", "", 10)
	}
}

func BenchmarkSearchStationsMiss(b *testing.B) {
	for b.Loop() {
		SearchStations("qqqqzzzz", "", 10)
	}
}

func BenchmarkNetworkStatistics(b *testing.B) {
	for b.Loop() {
		NetworkStatistics()
	}
}

func BenchmarkNetworkGeoJSON(b *testing.B) {
	for b.Loop() {
		NetworkGeoJSON("")
	}
}

func BenchmarkStationsGeoJSON(b *testing.B) {
	for b.Loop() {
		StationsGeoJSON("")
	}
}

func BenchmarkNearbyStations(b *testing.B) {
	for b.Loop() {
		NearbyStations(29.61, 52.53, 0, 5)
	}
}

func BenchmarkPlanTrip(b *testing.B) {
	for b.Loop() {
		if _, err := PlanTrip("L2-01", "L1-01"); err != nil {
			b.Fatal(err)
		}
	}
}
