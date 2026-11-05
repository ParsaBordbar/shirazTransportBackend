package services

import (
	"encoding/json"
	"os"
	"testing"
	"time"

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

func BenchmarkPlanTripParallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := PlanTrip("L1-01", "L2-05"); err != nil {
				b.Error(err)
			}
		}
	})
}

func BenchmarkTodayStatus(b *testing.B) {
	seedBenchHolidays(b)
	now := time.Now()
	for b.Loop() {
		TodayStatus(now)
	}
}

func BenchmarkHolidaysOneYear(b *testing.B) {
	seedBenchHolidays(b)
	for b.Loop() {
		Holidays(1405)
	}
}

// seedBenchHolidays loads about three years' worth of holidays, the size of the
// production cache.
func seedBenchHolidays(b *testing.B) {
	b.Helper()
	holidays := map[string][]string{}
	day := time.Date(2025, 3, 21, 12, 0, 0, 0, time.UTC)
	for i := range 80 {
		holidays[dayKey(day.AddDate(0, 0, i*13))] = []string{"occasion"}
	}
	calendarCache.mu.Lock()
	calendarCache.replace(holidays, []int{1404, 1405, 1406}, time.Now())
	calendarCache.mu.Unlock()
}

func BenchmarkSearchBusStops(b *testing.B) {
	for b.Loop() {
		SearchBusStops("بلوار", 10)
	}
}

func BenchmarkResolveBusStopPartial(b *testing.B) {
	name := store.BusStops()[0].Name
	for b.Loop() {
		_, _ = ResolveBusStop(name[:len(name)/2])
	}
}

func BenchmarkPlanBusTrip(b *testing.B) {
	stops := store.BusStops()
	from, to := stops[0].ID, stops[len(stops)-1].ID
	for b.Loop() {
		_, _ = PlanBusTrip(from, to)
	}
}

func BenchmarkNearbyBusStops(b *testing.B) {
	for b.Loop() {
		NearbyBusStops(29.62, 52.53, 0, 5)
	}
}

func BenchmarkPlanJourneyFromCoordinates(b *testing.B) {
	from, to := CoordEndpoint(29.62, 52.53), CoordEndpoint(29.70, 52.46)
	for b.Loop() {
		_, _ = PlanJourney(from, to, TripOptions{}, 0)
	}
}

func BenchmarkMarshalBusGeoJSON(b *testing.B) {
	for b.Loop() {
		if _, err := json.Marshal(BusGeoJSON("")); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRenderedBusGeoJSON is what the handler pays, against the marshal above.
func BenchmarkRenderedBusGeoJSON(b *testing.B) {
	for b.Loop() {
		Rendered("bus-geojson:", func() any { return BusGeoJSON("") })
	}
}

func BenchmarkMarshalBusConnections(b *testing.B) {
	for b.Loop() {
		if _, err := json.Marshal(BusMetroConnections()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMarshalNetworkGeoJSON(b *testing.B) {
	for b.Loop() {
		if _, err := json.Marshal(NetworkGeoJSON("")); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMarshalAllBusStops(b *testing.B) {
	for b.Loop() {
		if _, err := json.Marshal(SearchBusStops("", 0)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildGTFSFeed(b *testing.B) {
	for b.Loop() {
		buildGTFSFeed()
	}
}
