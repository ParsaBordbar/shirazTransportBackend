package store

import (
	"math"
	"testing"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/utils"
)

func TestMain(m *testing.M) {
	if err := configs.LoadAll(); err != nil {
		panic("configs.LoadAll: " + err.Error())
	}
	if err := Build(); err != nil {
		panic("store.Build: " + err.Error())
	}
	m.Run()
}

func TestBuildAcceptsShippedDatasets(t *testing.T) {
	if len(AllStations()) == 0 {
		t.Fatal("no stations were indexed")
	}
	for _, line := range LineIDs() {
		if len(StationsOnLine(line)) == 0 {
			t.Errorf("line %q has no stations", line)
		}
	}
}

func TestStationIndexesAgree(t *testing.T) {
	for _, s := range AllStations() {
		got, ok := StationByID(s.ID)
		if !ok {
			t.Errorf("StationByID(%q) missing", s.ID)
			continue
		}
		if got.Name != s.Name {
			t.Errorf("StationByID(%q).Name = %q, want %q", s.ID, got.Name, s.Name)
		}
		if _, ok := IndexOnLine(s.ID); !ok {
			t.Errorf("IndexOnLine(%q) missing", s.ID)
		}
	}
}

func TestStationsOnLineAreContiguouslyOrdered(t *testing.T) {
	for _, line := range LineIDs() {
		for i, s := range StationsOnLine(line) {
			idx, ok := IndexOnLine(s.ID)
			if !ok {
				t.Errorf("%s: IndexOnLine(%q) missing", line, s.ID)
				continue
			}
			if idx != i {
				t.Errorf("%s: IndexOnLine(%q) = %d, want %d", line, s.ID, idx, i)
			}
			if s.LineID != line {
				t.Errorf("%s: station %q claims line_id %q", line, s.ID, s.LineID)
			}
		}
	}
}

func TestTransferEdgesAreBidirectional(t *testing.T) {
	for _, s := range AllStations() {
		for _, e := range Neighbors(s.ID) {
			if e.Kind != EdgeTransfer {
				continue
			}
			found := false
			for _, back := range Neighbors(e.To) {
				if back.Kind == EdgeTransfer && back.To == s.ID {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("transfer %s -> %s has no reverse edge", s.ID, e.To)
			}
			if e.Minutes != TransferMinutes() {
				t.Errorf("transfer %s -> %s costs %d minutes, want %d", s.ID, e.To, e.Minutes, TransferMinutes())
			}
		}
	}
}

func TestEveryEdgeTargetResolves(t *testing.T) {
	for _, s := range AllStations() {
		for _, e := range Neighbors(s.ID) {
			if _, ok := StationByID(e.To); !ok {
				t.Errorf("edge %s -> %s points at an unknown station", s.ID, e.To)
			}
			if e.Minutes <= 0 {
				t.Errorf("edge %s -> %s has non-positive weight %d", s.ID, e.To, e.Minutes)
			}
		}
	}
}

func TestGraphIsConnected(t *testing.T) {
	all := OperationalStations()
	if len(all) == 0 {
		t.Skip("no stations")
	}

	seen := map[string]bool{all[0].ID: true}
	queue := []string{all[0].ID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, e := range Neighbors(id) {
			if !seen[e.To] {
				seen[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}

	for _, s := range all {
		if !seen[s.ID] {
			t.Errorf("station %s is unreachable from %s", s.ID, all[0].ID)
		}
	}
}

func TestLinesUnderConstructionStayOffTheGraph(t *testing.T) {
	for _, lineID := range []string{"line3", "line4"} {
		if IsOperational(lineID) {
			t.Fatalf("%s reported operational", lineID)
		}
		if len(StationsOnLine(lineID)) == 0 {
			t.Fatalf("%s has no stations", lineID)
		}
		for _, s := range StationsOnLine(lineID) {
			if s.Status == StatusOperational {
				t.Errorf("%s inherits status %q, want the line's", s.ID, s.Status)
			}
			if len(Neighbors(s.ID)) != 0 {
				t.Errorf("%s has %d edges; an unopened station must have none", s.ID, len(Neighbors(s.ID)))
			}
		}
	}
	for _, s := range OperationalStations() {
		if s.Status != StatusOperational {
			t.Errorf("%s in OperationalStations with status %q", s.ID, s.Status)
		}
		for _, e := range Neighbors(s.ID) {
			if to, _ := StationByID(e.To); to.Status != StatusOperational {
				t.Errorf("edge %s -> %s leads onto an unopened station", s.ID, e.To)
			}
		}
	}
	if got, want := len(AllStations()), len(OperationalStations())+22; got != want {
		t.Errorf("AllStations = %d, want %d", got, want)
	}
}

// دولت and رحمت are unopened stations in the middle of an open line. The train
// passes through them, so they must neither carry edges nor split Line 2: the
// ride edge joins the open stations either side and still costs the time through.
func TestUnopenedMidLineStationsAreRiddenThrough(t *testing.T) {
	for _, id := range []string{"L2-03", "L2-04", "L2-08"} {
		if n := len(Neighbors(id)); n != 0 {
			t.Errorf("%s has %d edges, want none", id, n)
		}
	}
	found := false
	for _, e := range Neighbors("L2-02") {
		if e.Kind == EdgeRide && e.To == "L2-05" {
			found = true
			if e.Minutes != 5 {
				t.Errorf("Adel Abad -> Basij = %d min, want 5 (06:03 -> 06:08)", e.Minutes)
			}
		}
	}
	if !found {
		t.Errorf("no ride edge L2-02 -> L2-05 across the unopened stations: %+v", Neighbors("L2-02"))
	}
	open := OpenStationsOnLine("line2")
	if len(open) != 4 || open[0].ID != "L2-01" || open[len(open)-1].ID != "L2-06" {
		t.Errorf("open Line 2 = %v, want L2-01, L2-02, L2-05, L2-06", open)
	}
}

func TestOperationalStationsAreLocated(t *testing.T) {
	for _, s := range AllStations() {
		if s.Status == StatusOperational && !Located(s) {
			t.Errorf("%s is open but unlocated", s.ID)
		}
		if Located(s) && !configs.City.Contains(s.Lat, s.Lon) {
			t.Errorf("%s lies outside Shiraz", s.ID)
		}
	}
}

func TestPlannedInterchangesAreAdvertisedOneWay(t *testing.T) {
	for _, tc := range []struct{ planned, open, line string }{{"L3-01", "L1-18", "line3"}, {"L4-01", "L1-06", "line4"}} {
		if got := PartnersOf(tc.planned); len(got) != 1 || got[0] != tc.open {
			t.Errorf("PartnersOf(%s) = %v, want [%s]", tc.planned, got, tc.open)
		}
		l, _ := LineByID(tc.line)
		if len(l.Connections) != 1 || l.Connections[0].ToStationID != tc.open {
			t.Errorf("%s connections = %+v, want one to %s", tc.line, l.Connections, tc.open)
		}
		l1, _ := LineByID("line1")
		for _, c := range l1.Connections {
			if c.LineID == tc.line {
				t.Errorf("line1 advertises a connection to unopened %s", tc.line)
			}
		}
		for _, i := range Interchanges() {
			if i.ID == tc.planned {
				t.Errorf("Interchanges() lists unopened %s", tc.planned)
			}
		}
	}
}

func TestInterchangesHavePartners(t *testing.T) {
	for _, s := range Interchanges() {
		partners := PartnersOf(s.ID)
		if len(partners) == 0 {
			t.Errorf("interchange %s has no partner", s.ID)
			continue
		}
		for _, p := range partners {
			partner, ok := StationByID(p)
			if !ok {
				t.Errorf("interchange %s references unknown partner %s", s.ID, p)
				continue
			}
			if partner.LineID == s.LineID {
				t.Errorf("interchange %s partners with %s on the same line %q", s.ID, p, s.LineID)
			}
		}
	}
}

// The Line 2 ends are pinned by the published timetable: Ghahremanan 06:00 →
// Shohadaye Adel Abad 06:03 → Basij 06:08 → Imam Hossein 06:12, and back
// Imam Hossein 06:20 → Basij 06:24 → Adel Abad 06:29. Indices count the unopened
// stations too: Shokoufeh is 0, Ghahremanan 1, Adel Abad 2, Basij 5, 15 Khordad
// 6 and Imam Hossein 7.
func TestLineTwoSegmentsMatchTimetable(t *testing.T) {
	cases := []struct{ from, to, want int }{
		{1, 2, 3}, {1, 5, 8}, {1, 7, 12}, {7, 5, 4}, {7, 2, 9}, {7, 1, 12},
	}
	for _, c := range cases {
		if got := TravelMinutes("line2", c.from, c.to); got != c.want {
			t.Errorf("TravelMinutes(line2, %d, %d) = %d, want %d", c.from, c.to, got, c.want)
		}
	}
}

func TestTravelMinutesIsSymmetricAndMonotonic(t *testing.T) {
	for _, line := range LineIDs() {
		n := len(StationsOnLine(line))
		if n < 3 {
			continue
		}
		if got := TravelMinutes(line, 0, 0); got != 0 {
			t.Errorf("TravelMinutes(%s, 0, 0) = %d, want 0", line, got)
		}
		forward := TravelMinutes(line, 0, n-1)
		backward := TravelMinutes(line, n-1, 0)
		if forward != backward {
			t.Errorf("TravelMinutes(%s) = %d forward but %d backward", line, forward, backward)
		}
		if short := TravelMinutes(line, 0, 1); short >= forward {
			t.Errorf("TravelMinutes(%s, 0, 1) = %d is not shorter than the full line (%d)", line, short, forward)
		}
	}
}

func TestFareAndLineLookups(t *testing.T) {
	for _, line := range LineIDs() {
		if _, ok := LineByID(line); !ok {
			t.Errorf("LineByID(%q) missing; the line has stations but no metadata", line)
		}
	}
}

func TestBusIndexAgreesWithDataset(t *testing.T) {
	routes := BusRoutes()
	if len(routes) == 0 {
		t.Fatal("no bus routes indexed")
	}
	calls := 0
	for _, r := range routes {
		got, ok := BusRouteByID(r.ID)
		if !ok || got.ID != r.ID {
			t.Errorf("BusRouteByID(%q) missing", r.ID)
		}
		if len(BusRouteStopIDs(r.ID)) != len(r.Stops) {
			t.Errorf("route %s: %d stop ids for %d stops", r.ID, len(BusRouteStopIDs(r.ID)), len(r.Stops))
		}
		if r.From != r.Stops[0].Name || r.To != r.Stops[len(r.Stops)-1].Name {
			t.Errorf("route %s: from/to %q/%q disagree with the stop list", r.ID, r.From, r.To)
		}
		for _, call := range r.Stops {
			calls++
			stop, ok := BusStopByID(call.StopID)
			if !ok {
				t.Errorf("route %s: stop %q not in the stop index", r.ID, call.StopID)
				continue
			}
			if stop.MetroStationID != call.MetroStationID {
				t.Errorf("route %s: call at %s links to %q but the stop says %q", r.ID, call.StopID, call.MetroStationID, stop.MetroStationID)
			}
			byName, ok := BusStopByName(call.Name)
			if !ok || byName.ID != call.StopID {
				t.Errorf("route %s: spelling %q resolves to %q, want %s", r.ID, call.Name, byName.ID, call.StopID)
			}
			found := false
			for _, id := range stop.Routes {
				if id == r.ID {
					found = true
				}
			}
			if !found {
				t.Errorf("route %s calls at %s but the stop does not list it", r.ID, call.StopID)
			}
		}
	}
	if len(BusStops()) == 0 || len(BusStops()) >= calls {
		t.Errorf("%d stops for %d calls; every stop should be served and most more than once", len(BusStops()), calls)
	}
	for _, s := range BusStops() {
		if len(s.Routes) == 0 {
			t.Errorf("stop %s (%s) is served by no route", s.ID, s.Name)
		}
	}
}

func TestBusMetroLinksResolveBothWays(t *testing.T) {
	linked := 0
	for _, s := range AllStations() {
		for _, id := range BusStopsAtMetro(s.ID) {
			linked++
			stop, ok := BusStopByID(id)
			if !ok || stop.MetroStationID != s.ID {
				t.Errorf("station %s lists stop %s, which links back to %q", s.ID, id, stop.MetroStationID)
			}
		}
		for _, id := range BusRoutesAtMetro(s.ID) {
			r, ok := BusRouteByID(id)
			if !ok {
				t.Errorf("station %s lists unknown route %q", s.ID, id)
				continue
			}
			found := false
			for _, m := range r.MetroStations {
				if m == s.ID {
					found = true
				}
			}
			if !found {
				t.Errorf("station %s lists route %s, which does not list the station", s.ID, id)
			}
		}
	}
	if linked == 0 {
		t.Fatal("no bus stop is linked to any metro station")
	}
}

func TestBusStopKeyFoldsPublishedVariants(t *testing.T) {
	pairs := [][2]string{
		{"بولوار رحمت", "بلوار رحمت"},
		{"چهار راه آریا", "چهارراه آریا"},
		{"پایانه ولی عصر", "پایانه ولیعصر"},
		{"پایانه ولعصر", "پایانه ولیعصر"},
		{"میدان امام حسین ع", "میدان امام حسین (ع)"},
		{"فخر آباد", "فخرآباد"},
		{"حسینه", "حسینیه"},
	}
	for _, p := range pairs {
		if BusStopKey(p[0]) != BusStopKey(p[1]) {
			t.Errorf("BusStopKey(%q) = %q, BusStopKey(%q) = %q; want equal", p[0], BusStopKey(p[0]), p[1], BusStopKey(p[1]))
		}
	}
}

func TestBusStopsAreLocatedConsistently(t *testing.T) {
	located, named := 0, 0
	for _, s := range BusStops() {
		if !s.Located() {
			if s.CoordMatch != "" || s.OSMNodeID != 0 {
				t.Errorf("stop %s (%s) has no coordinates but coord_match %q / osm_node_id %d", s.ID, s.Name, s.CoordMatch, s.OSMNodeID)
			}
			continue
		}
		located++
		if !configs.City.Contains(s.Lat, s.Lon) {
			t.Errorf("stop %s (%s) is outside Shiraz: %.5f,%.5f", s.ID, s.Name, s.Lat, s.Lon)
		}
		switch s.CoordMatch {
		case "name":
			named++
			if s.OSMNodeID == 0 {
				t.Errorf("stop %s (%s) matched by name but carries no osm_node_id", s.ID, s.Name)
			}
		case "order":
		default:
			t.Errorf("stop %s (%s): coord_match %q", s.ID, s.Name, s.CoordMatch)
		}
	}
	if located*2 < len(BusStops()) {
		t.Errorf("only %d of %d bus stops are located; the OSM import should cover more than half", located, len(BusStops()))
	}
	if named == 0 {
		t.Error("no stop is matched by name")
	}
}

func TestBusRouteCallsCarryStopCoordinates(t *testing.T) {
	for _, r := range BusRoutes() {
		if r.Source != "operator" && r.Source != "osm" {
			t.Errorf("route %s: source %q", r.ID, r.Source)
		}
		for _, c := range r.Stops {
			s, _ := BusStopByID(c.StopID)
			if c.Lat != s.Lat || c.Lon != s.Lon {
				t.Errorf("route %s call at %s: %.5f,%.5f but the stop says %.5f,%.5f", r.ID, c.StopID, c.Lat, c.Lon, s.Lat, s.Lon)
			}
		}
	}
}

func TestBusShapesBelongToRoutesAndStayOnRoute(t *testing.T) {
	withShape := 0
	for _, r := range BusRoutes() {
		shapes := BusShapes(r.ID)
		if len(shapes) == 0 {
			if r.Source == "osm" {
				t.Errorf("route %s comes from OSM but has no shape", r.ID)
			}
			if r.LengthKm != 0 {
				t.Errorf("route %s has length %.2f km but no shape", r.ID, r.LengthKm)
			}
			continue
		}
		withShape++
		if len(shapes) > 2 {
			t.Errorf("route %s has %d shapes", r.ID, len(shapes))
		}
		if r.LengthKm <= 0 {
			t.Errorf("route %s has shapes but length %.2f", r.ID, r.LengthKm)
		}
		for _, sh := range shapes {
			if sh.RouteID != r.ID {
				t.Errorf("shape for %s indexed under %s", sh.RouteID, r.ID)
			}
			if sh.LengthKm < 1 || sh.LengthKm > 60 {
				t.Errorf("route %s %s: length %.2f km is implausible", r.ID, sh.Direction, sh.LengthKm)
			}
			for p, part := range sh.Parts {
				for i := 1; i < len(part); i++ {
					a, b := part[i-1], part[i]
					if d := utils.HaversineMeters(a[1], a[0], b[1], b[0]); d > 6000 {
						t.Errorf("route %s %s part %d: %.0f m jump between points %d and %d; a straight highway is a few km, a gap across town is not", r.ID, sh.Direction, p, d, i-1, i)
					}
				}
			}
		}
		// A located stop on the route must sit on one of its polylines; the
		// import rejects anything further than 150 m, so a regression here
		// means someone edited coordinates by hand.
		for _, c := range r.Stops {
			if c.Lat == 0 && c.Lon == 0 {
				continue
			}
			best := 1e12
			for _, sh := range shapes {
				for _, part := range sh.Parts {
					for i := 1; i < len(part); i++ {
						if d := metersFromSegment(c.Lat, c.Lon, part[i-1], part[i]); d < best {
							best = d
						}
					}
				}
			}
			if best > 400 {
				t.Errorf("route %s: stop %s (%s) is %.0f m from the route's polyline", r.ID, c.StopID, c.Name, best)
			}
		}
	}
	if withShape < 40 {
		t.Errorf("only %d routes have OSM geometry", withShape)
	}
}

// metersFromSegment is the distance from a point to a [lon, lat] segment on a
// locally flat earth, which is exact enough at city scale.
func metersFromSegment(lat, lon float64, a, b [2]float64) float64 {
	kx := 111320 * math.Cos(lat*math.Pi/180)
	ky := 110540.0
	px, py := (lon-a[0])*kx, (lat-a[1])*ky
	bx, by := (b[0]-a[0])*kx, (b[1]-a[1])*ky
	l := bx*bx + by*by
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, (px*bx+py*by)/l))
	}
	return math.Hypot(px-t*bx, py-t*by)
}
