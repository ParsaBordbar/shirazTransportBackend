package services

import (
	"errors"
	"testing"

	"shirazMetro/internal/models"
	"shirazMetro/internal/store"
)

func ridden(t models.BusTrip) int {
	n := 0
	for _, l := range t.Legs {
		n += len(l.Stops) - 1
	}
	return n
}

func stopID(t *testing.T, name string) string {
	t.Helper()
	s, ok := store.BusStopByName(name)
	if !ok {
		t.Fatalf("no bus stop named %q", name)
	}
	return s.ID
}

func TestBusTripLegsChain(t *testing.T) {
	trip, err := PlanBusTrip("پایانه نمازی", "شهرک گلستان")
	if err != nil {
		t.Fatalf("PlanBusTrip: %v", err)
	}
	if len(trip.Legs) == 0 {
		t.Fatal("no legs")
	}
	if trip.Transfers != len(trip.Legs)-1 {
		t.Errorf("transfers = %d with %d legs", trip.Transfers, len(trip.Legs))
	}
	for i, l := range trip.Legs {
		if len(l.Stops) < 2 {
			t.Errorf("leg %d rides %d stops; a leg must board and alight", i, len(l.Stops))
			continue
		}
		r, ok := store.BusRouteByID(l.RouteID)
		if !ok {
			t.Errorf("leg %d names unknown route %q", i, l.RouteID)
			continue
		}
		ids := store.BusRouteStopIDs(r.ID)
		pos := -1
		for j, id := range ids {
			if id == l.Stops[0].ID {
				pos = j
			}
		}
		if pos < 0 {
			t.Errorf("leg %d boards at %s, not on route %s", i, l.Stops[0].ID, r.ID)
			continue
		}
		dir := 0
		if pos+1 < len(ids) && ids[pos+1] == l.Stops[1].ID {
			dir = 1
		} else if pos > 0 && ids[pos-1] == l.Stops[1].ID {
			dir = -1
		}
		if dir == 0 {
			t.Errorf("leg %d: %s does not follow %s on route %s", i, l.Stops[1].ID, l.Stops[0].ID, r.ID)
			continue
		}
		for k, st := range l.Stops {
			if want := ids[pos+k*dir]; want != st.ID {
				t.Errorf("leg %d stop %d = %s, route %s has %s there", i, k, st.ID, r.ID, want)
			}
		}
		if i > 0 {
			prevLast := trip.Legs[i-1].Stops[len(trip.Legs[i-1].Stops)-1]
			if prevLast.ID != l.Stops[0].ID {
				t.Errorf("leg %d boards at %s but the previous leg alights at %s", i, l.Stops[0].ID, prevLast.ID)
			}
		}
	}
	if trip.Legs[0].Stops[0].ID != trip.From.ID {
		t.Errorf("first leg boards at %s, from is %s", trip.Legs[0].Stops[0].ID, trip.From.ID)
	}
	last := trip.Legs[len(trip.Legs)-1].Stops
	if last[len(last)-1].ID != trip.To.ID {
		t.Errorf("last leg alights at %s, to is %s", last[len(last)-1].ID, trip.To.ID)
	}
}

func TestBusTripPrefersDirectRoute(t *testing.T) {
	trip, err := PlanBusTrip("ابیوردی", "چهارراه زندان")
	if err != nil {
		t.Fatalf("PlanBusTrip: %v", err)
	}
	if trip.Transfers != 0 {
		t.Errorf("transfers = %d, want a direct ride; legs: %+v", trip.Transfers, trip.Legs)
	}
	if trip.Legs[0].RouteID != "1" {
		t.Errorf("route = %s, want 1", trip.Legs[0].RouteID)
	}
}

func TestBusTripIsSymmetric(t *testing.T) {
	for _, p := range [][2]string{{"پایانه نمازی", "شهرک گلستان"}, {"روستای کفترک", "گویم"}, {"میدان امام حسین", "قلات"}} {
		there, err := PlanBusTrip(p[0], p[1])
		if err != nil {
			t.Fatalf("%v: %v", p, err)
		}
		back, err := PlanBusTrip(p[1], p[0])
		if err != nil {
			t.Fatalf("%v reversed: %v", p, err)
		}
		if there.Transfers != back.Transfers || ridden(there) != ridden(back) {
			t.Errorf("%v: %d transfers/%d stops there, %d/%d back", p, there.Transfers, ridden(there), back.Transfers, ridden(back))
		}
	}
}

func TestBusTripAcceptsStopIDsAndSpellings(t *testing.T) {
	byID, err := PlanBusTrip(stopID(t, "پایانه نمازی"), stopID(t, "پل معالی آباد"))
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	byName, err := PlanBusTrip("پایانه نمازی", "پل معالی آباد")
	if err != nil {
		t.Fatalf("by name: %v", err)
	}
	byAlias, err := PlanBusTrip("پایانه ولعصر", "پل معالي اباد") // typo alias and Arabic yeh
	if err != nil {
		t.Fatalf("by alias: %v", err)
	}
	if byID.From.ID != byName.From.ID || byID.To.ID != byName.To.ID {
		t.Errorf("id and name resolved to different stops: %+v vs %+v", byID.From, byName.From)
	}
	if byAlias.To.ID != byID.To.ID {
		t.Errorf("alias spelling resolved to %s, id to %s", byAlias.To.ID, byID.To.ID)
	}
	if byID.Transfers != 0 {
		t.Errorf("Namazi terminal to Maali Abad bridge should be a direct ride, got %d transfers", byID.Transfers)
	}
}

func TestBusTripRejectsBadEnds(t *testing.T) {
	cases := []struct {
		from, to string
		want     error
	}{
		{"نمازی", "نمازی", ErrBusSameStop},
		{stopID(t, "نمازی"), "نمازی", ErrBusSameStop},
		{"xyzzy", "نمازی", ErrBusStopUnknown},
		{"BS-999", "نمازی", ErrBusStopUnknown},
		{"ایستگاه", "نمازی", ErrBusStopAmbiguous},
		{"L1-13", "نمازی", ErrBusStopUnknown}, // metro IDs are not bus stops
	}
	for _, tc := range cases {
		_, err := PlanBusTrip(tc.from, tc.to)
		if !errors.Is(err, tc.want) {
			t.Errorf("PlanBusTrip(%q, %q) = %v, want %v", tc.from, tc.to, err, tc.want)
		}
		var match *BusStopMatchError
		if errors.Is(tc.want, ErrBusStopAmbiguous) && (!errors.As(err, &match) || len(match.Candidates) == 0) {
			t.Errorf("ambiguous %q should list candidates, got %v", tc.from, err)
		}
	}
}

func TestBusStopSearchFoldsSpellings(t *testing.T) {
	for _, q := range []string{"فخرآباد", "فخر آباد", "فخر اباد"} {
		r := SearchBusStops(q, 0)
		if r.Count != 1 {
			t.Errorf("SearchBusStops(%q) = %d stops, want 1: %+v", q, r.Count, r.Stops)
			continue
		}
		if len(r.Stops[0].Aliases) == 0 {
			t.Errorf("%q: the two published spellings should be one stop with an alias", q)
		}
	}
	if r := SearchBusStops("", 0); r.Count != len(store.BusStops()) {
		t.Errorf("empty query lists %d stops, store has %d", r.Count, len(store.BusStops()))
	}
	if r := SearchBusStops("", 3); r.Count != 3 {
		t.Errorf("limit 3 returned %d", r.Count)
	}
	exact := SearchBusStops("نمازی", 0)
	if exact.Count == 0 || store.BusStopKey(exact.Stops[0].Name) != store.BusStopKey("نمازی") {
		t.Errorf("exact spelling should rank first, got %+v", exact.Stops)
	}
}

func TestBusRoutesIndexFilters(t *testing.T) {
	all, err := BusRoutesIndex("")
	if err != nil {
		t.Fatal(err)
	}
	if all.Count != len(store.BusRoutes()) {
		t.Fatalf("unfiltered index has %d routes, store has %d", all.Count, len(store.BusRoutes()))
	}
	id := stopID(t, "پایانه نمازی")
	at, err := BusRoutesIndex(id)
	if err != nil {
		t.Fatal(err)
	}
	stop, _ := store.BusStopByID(id)
	if at.Count == 0 || at.Count != len(stop.Routes) {
		t.Errorf("routes at %s: index says %d, stop record says %d", id, at.Count, len(stop.Routes))
	}
	byName, err := BusRoutesIndex("پایانه نمازی")
	if err != nil || byName.Count != at.Count {
		t.Errorf("filter by name = %d routes (%v), by id = %d", byName.Count, err, at.Count)
	}
	if _, err := BusRoutesIndex("ایستگاه"); !errors.Is(err, ErrBusStopAmbiguous) {
		t.Errorf("ambiguous stop filter = %v, want ErrBusStopAmbiguous", err)
	}
}

func TestBusAtMetroStation(t *testing.T) {
	c, ok := BusAtMetroStation("L1-13")
	if !ok || len(c.Stops) == 0 || len(c.Routes) == 0 {
		t.Fatalf("Namazi should have bus stops and routes: ok=%v stops=%d routes=%d", ok, len(c.Stops), len(c.Routes))
	}
	for _, s := range c.Stops {
		if s.MetroStationID != "L1-13" {
			t.Errorf("stop %s at L1-13 links to %q", s.ID, s.MetroStationID)
		}
	}
	if _, ok := BusAtMetroStation("L9-99"); ok {
		t.Error("unknown station reported as found")
	}
	if c, ok := BusAtMetroStation("L1-01"); !ok || len(c.Stops) != 0 {
		t.Errorf("the airport station has no verified bus stop, got %d", len(c.Stops))
	}
}

func TestBusPositionsInvalidateOnRebuild(t *testing.T) {
	before := busPositions.get(buildBusPositions)
	if err := store.Build(); err != nil {
		t.Fatalf("store.Build: %v", err)
	}
	after := busPositions.get(buildBusPositions)
	if len(before) != len(after) {
		t.Fatalf("position index changed size across an identical rebuild: %d -> %d", len(before), len(after))
	}
	if busPositions.gen != store.Generation() {
		t.Errorf("memo generation %d, store %d", busPositions.gen, store.Generation())
	}
}
