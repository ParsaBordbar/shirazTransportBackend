package store

import (
	"strings"
	"testing"

	"shiraztransport/internal/configs"
)

// Every pack in the binary must pass every invariant, so adding a city is covered by
// `go test ./...` without writing a test for it. It runs on a copy of nothing: each
// pack replaces the loaded globals, so the default city is restored for later tests.
func TestEveryShippedCityBuilds(t *testing.T) {
	t.Cleanup(func() {
		if err := configs.LoadCity(configs.DefaultCity); err != nil {
			t.Fatal(err)
		}
		if err := Build(); err != nil {
			t.Fatal(err)
		}
	})

	cities, err := configs.Cities()
	if err != nil || len(cities) == 0 {
		t.Fatalf("cities = %v, %v", cities, err)
	}
	for _, id := range cities {
		t.Run(id, func(t *testing.T) {
			if err := configs.LoadCity(id); err != nil {
				t.Fatal(err)
			}
			if err := Build(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Shiraz's travel times moved from Go into lines.json; these pin them to the values
// the old code computed, which the Line 2 poster test also relies on.
func TestRideTimesAreCumulativeAndSymmetric(t *testing.T) {
	if got := TravelMinutes("line1", 0, 19); got != 42 {
		t.Errorf("line1 end to end = %d, want 42", got)
	}
	// Ghahremanan (index 1) to Imam Hossein (index 7), the open termini.
	if got := TravelMinutes("line2", 1, 7); got != 12 {
		t.Errorf("line2 terminus to terminus = %d, want 12", got)
	}
	// Default segment cost on a line with no segment_minutes.
	if got := TravelMinutes("line3", 0, 3); got != 3*configs.City.DefaultSegmentMinutes {
		t.Errorf("line3 three hops = %d", got)
	}
	for _, line := range []string{"line1", "line2", "line3", "line4"} {
		n := len(StationsOnLine(line))
		for a := range n {
			for b := range n {
				if TravelMinutes(line, a, b) != TravelMinutes(line, b, a) {
					t.Errorf("%s %d<->%d is not symmetric", line, a, b)
				}
			}
		}
	}
}

func TestBuildCatchesPackMistakes(t *testing.T) {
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
	line := func(id string) int {
		for i, l := range configs.MetroLines.Lines {
			if l.ID == id {
				return i
			}
		}
		t.Fatalf("no line %s", id)
		return -1
	}

	t.Run("segment count", func(t *testing.T) {
		load(t)
		configs.MetroLines.Lines[line("line2")].SegmentMinutes = []int{1, 2}
		if err := Build(); err == nil || !strings.Contains(err.Error(), "segment_minutes") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("non-positive segment", func(t *testing.T) {
		load(t)
		configs.MetroLines.Lines[line("line2")].SegmentMinutes = []int{2, 3, 2, 0, 1, 2, 2, 2, 2}
		if err := Build(); err == nil || !strings.Contains(err.Error(), "positive") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("station count", func(t *testing.T) {
		load(t)
		configs.MetroLines.Lines[line("line2")].StationCount = 99
		if err := Build(); err == nil || !strings.Contains(err.Error(), "station_count") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("schedule names an unknown station", func(t *testing.T) {
		load(t)
		sched, _ := configs.ScheduleFor("line2")
		sched.ScheduleTimesForward["ایستگاه خیالی"] = sched.ScheduleTimesForward["دولت"]
		if err := Build(); err == nil || !strings.Contains(err.Error(), "not a station") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("schedule names an unopened station", func(t *testing.T) {
		load(t)
		sched, _ := configs.ScheduleFor("line2")
		sched.ScheduleTimesForward["رحمت"] = sched.ScheduleTimesForward["بسیج"]
		if err := Build(); err == nil || !strings.Contains(err.Error(), "not open") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("station outside the box", func(t *testing.T) {
		load(t)
		configs.City.Bounds.MaxLat = 29.5
		if err := Build(); err == nil || !strings.Contains(err.Error(), "outside Shiraz") {
			t.Errorf("got %v", err)
		}
	})
}
