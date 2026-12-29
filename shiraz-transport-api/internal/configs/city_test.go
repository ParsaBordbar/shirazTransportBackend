package configs

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// fixture copies the synthetic pack into memory so each case can break one thing.
func fixture(t *testing.T) fstest.MapFS {
	t.Helper()
	root := os.DirFS("testdata/testville")
	out := fstest.MapFS{}
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, p)
		if err != nil {
			return err
		}
		out[p] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func replace(t *testing.T, pack fstest.MapFS, file, old, new string) {
	t.Helper()
	s := string(pack[file].Data)
	if !strings.Contains(s, old) {
		t.Fatalf("%s does not contain %q", file, old)
	}
	pack[file] = &fstest.MapFile{Data: []byte(strings.Replace(s, old, new, 1))}
}

func TestLoadFSRefusesBrokenPacks(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(t *testing.T, p fstest.MapFS)
		wants string
	}{
		{"no manifest", func(t *testing.T, p fstest.MapFS) { delete(p, "city.json") }, "city.json"},
		{"misspelt setting", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", `"transfer_minutes"`, `"transfer_minuets"`)
		}, "unknown field"},
		{"bad timezone", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", "Europe/Berlin", "Europe/Nowhere")
		}, "timezone"},
		{"bad calendar", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", `"gregorian"`, `"lunar"`)
		}, "calendar"},
		{"inverted bounds", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", `"max_lat": 11.0`, `"max_lat": 9.0`)
		}, "bounds"},
		{"zero transfer", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", `"transfer_minutes": 3`, `"transfer_minutes": 0`)
		}, "transfer_minutes"},
		{"bad id", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "city.json", `"testville"`, `"Test Ville"`)
		}, "id"},
		{"no website", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "network.json", `"https://transit.example.org"`, `""`)
		}, "website"},
		{"line without stations", func(t *testing.T, p fstest.MapFS) { delete(p, "stations/blue.json") }, "stations/blue.json"},
		{"stray station file", func(t *testing.T, p fstest.MapFS) {
			p["stations/purple.json"] = &fstest.MapFile{Data: []byte(`{"stationsList":[]}`)}
		}, "stations/purple.json"},
		{"stray schedule file", func(t *testing.T, p fstest.MapFS) {
			p["schedules/blu.json"] = &fstest.MapFile{Data: []byte(`{}`)}
		}, "schedules/blu.json"},
		{"no headway", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "schedules/red.json", `"headway_minutes": 30`, `"headway_minutes": 0`)
		}, "headway"},
		{"bad time", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "schedules/red.json", `"05:20"`, `"5am"`)
		}, "HH:MM"},
		{"past midnight", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "schedules/red.json", `"23:50"`, `"00:30"`)
		}, "past midnight"},
		{"fares without currency", func(t *testing.T, p fstest.MapFS) {
			replace(t, p, "fares.json", `"EUR"`, `""`)
		}, "currency"},
	}

	// A refused pack must leave the loaded city untouched.
	if err := LoadFS(fixture(t)); err != nil {
		t.Fatalf("the fixture itself does not load: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pack := fixture(t)
			tc.edit(t, pack)
			err := LoadFS(pack)
			if err == nil {
				t.Fatal("loaded a broken pack")
			}
			if !strings.Contains(err.Error(), tc.wants) {
				t.Errorf("error %q does not mention %q", err, tc.wants)
			}
			if City.ID != "testville" || len(StationLists()) != 3 {
				t.Errorf("a refused pack changed the loaded city: %q", City.ID)
			}
		})
	}
}

func TestOptionalFilesMayBeAbsent(t *testing.T) {
	pack := fixture(t)
	delete(pack, "fares.json")
	delete(pack, "schedules/red.json")
	if err := LoadFS(pack); err != nil {
		t.Fatal(err)
	}
	if MetroFares.Fares == nil || len(MetroFares.Fares) != 0 {
		t.Errorf("fares = %#v, want an empty list", MetroFares.Fares)
	}
	if Terminals.Terminals == nil || len(Terminals.Terminals) != 0 || Terminals.Notes == nil {
		t.Errorf("terminals = %#v, want empty lists", Terminals)
	}
	if RailStations.Stations == nil || len(RailStations.Stations) != 0 || RailStations.Notes == nil {
		t.Errorf("rail stations = %#v, want empty lists", RailStations)
	}
	if len(TimetabledLines()) != 0 {
		t.Errorf("timetabled = %v, want none", TimetabledLines())
	}
}

func TestOSMBoxDefaultsToBounds(t *testing.T) {
	if err := LoadFS(fixture(t)); err != nil {
		t.Fatal(err)
	}
	if City.OSMBox() != City.Bounds {
		t.Errorf("OSM box = %+v, bounds = %+v", City.OSMBox(), City.Bounds)
	}
	if City.RedisPrefix != "hist:testville:" {
		t.Errorf("redis prefix = %q", City.RedisPrefix)
	}
}

func TestLoadCityRejectsUnknownNames(t *testing.T) {
	err := LoadCity("atlantis")
	if err == nil || !strings.Contains(err.Error(), "atlantis") || !strings.Contains(err.Error(), DefaultCity) {
		t.Errorf("want an error naming the city and what is available, got %v", err)
	}
}
