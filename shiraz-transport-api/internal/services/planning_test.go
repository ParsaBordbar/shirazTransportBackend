package services

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

// --- Accessible routing -----------------------------------------------------

// A wheelchair route may not begin or end at a station without step-free
// access. Refusing with the reason beats returning a route the rider cannot use.
func TestWheelchairRouteRefusesInaccessibleEnds(t *testing.T) {
	if _, err := PlanTripWith("L1-01", "L2-05", TripOptions{Wheelchair: true}); err == nil {
		t.Fatal("expected a refusal: L2-05 wheelchair access is \"planned\"")
	} else if !strings.Contains(err.Error(), "step-free") {
		t.Errorf("error should say why the trip is impossible, got %q", err)
	}

	// The same pair must still plan fine without the constraint.
	if _, err := PlanTrip("L1-01", "L2-05"); err != nil {
		t.Fatalf("unconstrained plan should still work: %v", err)
	}
}

// Every station a wheelchair route stops at must be step-free — and the plan
// must say so.
func TestWheelchairRouteIsStepFree(t *testing.T) {
	plan, err := PlanTripWith("L1-01", "L2-06", TripOptions{Wheelchair: true})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Accessible {
		t.Error("a wheelchair route must report step_free_accessible")
	}
	for _, id := range usedStations(plan) {
		if !stepFree(id) {
			t.Errorf("route stops at %s, which is not step-free", id)
		}
	}
}

// The constraint is part of the cache key: an unconstrained plan must never be
// served to a caller who asked for a step-free one, or vice versa.
func TestWheelchairPlansAreCachedSeparately(t *testing.T) {
	plain, err := PlanTrip("L1-01", "L1-20")
	if err != nil {
		t.Fatal(err)
	}
	wc, err := PlanTripWith("L1-01", "L1-20", TripOptions{Wheelchair: true})
	if err != nil {
		t.Fatal(err)
	}
	if plain == wc {
		t.Error("constrained and unconstrained plans share a cache entry")
	}
}

// --- Time-aware planning ----------------------------------------------------

// Waiting for the first train is journey time the plan's own total leaves out,
// so the schedule total must exceed it.
func TestScheduleTripCountsTheWait(t *testing.T) {
	plan, err := PlanTrip("L1-01", "L1-12")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := ScheduleTrip(plan, "08:07", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if !sched.Timetabled {
		t.Fatalf("line 1 has a timetable; got %+v", sched)
	}
	if sched.BoardAt <= sched.DepartAfter {
		t.Errorf("board_at %q should be at or after depart_after %q", sched.BoardAt, sched.DepartAfter)
	}
	if sched.TotalMinutes <= plan.TotalMinutes {
		t.Errorf("total %d should exceed the ride total %d by the wait", sched.TotalMinutes, plan.TotalMinutes)
	}
	if sched.WaitMinutes+plan.TotalMinutes != sched.TotalMinutes {
		t.Errorf("wait %d + ride %d != total %d", sched.WaitMinutes, plan.TotalMinutes, sched.TotalMinutes)
	}
	if sched.ArriveAt == "" {
		t.Error("a timetabled schedule must report an arrival")
	}
}

// After the last train, inventing a departure would send a rider out for a train
// that is not running. The schedule must say so and return no arrival.
func TestScheduleTripAfterLastTrain(t *testing.T) {
	plan, err := PlanTrip("L1-01", "L1-12")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := ScheduleTrip(plan, "23:45", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if sched.Timetabled || sched.Note == "" {
		t.Errorf("expected an out-of-service answer, got %+v", sched)
	}
	if sched.ArriveAt != "" {
		t.Errorf("no train runs, so there is no arrival time; got %q", sched.ArriveAt)
	}
}

// A cross-line journey is timetabled on both legs on a weekday, and the Line 2
// leg boards a real 40-minute-headway departure rather than "as soon as you
// get there".
func TestScheduleTripBoardsLineTwoTimetable(t *testing.T) {
	plan, err := PlanTrip("L1-01", "L2-01")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := ScheduleTrip(plan, "08:00", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if !sched.Timetabled {
		t.Fatalf("both lines publish a weekday timetable; got %+v", sched)
	}
	last := sched.Steps[len(sched.Steps)-1]
	if last.Line != "line2" || !last.Timetabled {
		t.Fatalf("expected a timetabled line 2 leg, got %+v", last)
	}
	// Imam Hossein departs toward Ghahremanan at 06:20 + n×40, so the board
	// time must sit on that grid.
	dep, err := time.Parse(clockLayout, last.Board)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := time.Parse(clockLayout, "06:20")
	if gap := int(dep.Sub(first).Minutes()); gap < 0 || gap%40 != 0 {
		t.Errorf("line 2 board time %s is not on the 06:20 + 40n grid", last.Board)
	}
}

// Line 2 does not run on public holidays, so a holiday journey that needs it
// must say so instead of inventing a departure.
func TestScheduleTripRefusesClosedLine(t *testing.T) {
	plan, err := PlanTrip("L1-01", "L2-01")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := ScheduleTrip(plan, "08:00", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if sched.Timetabled || sched.Note == "" {
		t.Errorf("expected a closed-line answer, got %+v", sched)
	}
	if sched.ArriveAt != "" {
		t.Errorf("no line 2 train runs on a holiday, so there is no arrival; got %q", sched.ArriveAt)
	}
}

// --- Door-to-door -----------------------------------------------------------

// Coordinates must resolve to stations, produce both walking legs, and give a
// door-to-door total that is the sum of its parts.
func TestUnopenedStationsAreRefusedEverywhere(t *testing.T) {
	if _, err := PlanTrip("L3-02", "L1-01"); err == nil || !strings.Contains(err.Error(), "not open yet") {
		t.Errorf("PlanTrip from an unopened station: err = %v", err)
	}
	if _, err := PlanTrip("L1-01", "L4-08"); err == nil || !strings.Contains(err.Error(), "not open yet") {
		t.Errorf("PlanTrip to an unopened station: err = %v", err)
	}
	if _, err := PlanJourney(StationEndpoint("L3-08"), StationEndpoint("L1-01"), TripOptions{}, 1500); err == nil {
		t.Error("PlanJourney accepted an unopened station")
	}
	// Rah Ahan (L3-08) is the only station within walking distance of this point.
	if _, err := PlanJourney(CoordEndpoint(29.7647, 52.4284), StationEndpoint("L1-01"), TripOptions{}, 1500); err == nil || !strings.Contains(err.Error(), "no station within") {
		t.Errorf("PlanJourney boarded an unopened station: err = %v", err)
	}
	for _, n := range NearbyStations(29.7647, 52.4284, 0, 5).Stations {
		if n.Station.Status != store.StatusOperational {
			t.Errorf("NearbyStations returned unopened %s", n.Station.ID)
		}
	}
	for _, r := range SearchStations("گلستان", "", 20).Results {
		if r.Station.ID == "L3-07" {
			return
		}
	}
	t.Error("SearchStations does not find the unopened L3-07; unbuilt stations should still be searchable")
}

// An unopened station inside an open line (دولت on Line 2) is refused like any
// other, while a trip across it rides straight through and is headed for the
// open terminus, not the unbuilt end of the line.
func TestUnopenedStationOnAnOpenLine(t *testing.T) {
	if _, err := PlanTrip("L2-01", "L2-03"); err == nil || !strings.Contains(err.Error(), "not open yet") {
		t.Errorf("PlanTrip to an unopened Line 2 station: err = %v", err)
	}
	if _, err := CalculateSchedule("L2-01", "L2-04", false); err == nil || !strings.Contains(err.Error(), "not open yet") {
		t.Errorf("CalculateSchedule to an unopened station: err = %v", err)
	}
	if _, err := NextTrains("L2-03", "08:00", false, 2); err == nil || !strings.Contains(err.Error(), "not open yet") {
		t.Errorf("NextTrains at an unopened station: err = %v", err)
	}

	plan, err := PlanTrip("L2-01", "L2-05")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Path, []string{"L2-01", "L2-02", "L2-05"}) {
		t.Errorf("path = %v, want the unopened stations skipped", plan.Path)
	}
	if plan.TotalStops != 2 || plan.RideMinutes != 8 {
		t.Errorf("stops = %d, minutes = %d; want 2 stops in 8 minutes (06:00 -> 06:08)", plan.TotalStops, plan.RideMinutes)
	}
	if d := plan.Steps[0].Direction; d != "toward Imam Hussein" {
		t.Errorf("direction = %q, want the open terminus", d)
	}

	next, err := NextTrains("L2-05", "08:00", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range next.Departures {
		if d.TowardID != "L2-06" && d.TowardID != "L2-01" {
			t.Errorf("departure toward %s, want an open terminus", d.TowardID)
		}
	}
}

// Every name in a trip plan ships in both languages, like the rest of the API.
func TestTripPlanIsBilingual(t *testing.T) {
	plan, err := PlanTrip("L1-01", "L2-01")
	if err != nil {
		t.Fatal(err)
	}
	if plan.OriginName != "Shahid Dastgheib" || plan.OriginNameFa != "شهید دستغیب" {
		t.Errorf("origin = %q / %q", plan.OriginName, plan.OriginNameFa)
	}
	if plan.DestinationName != "Ghahremanan" || plan.DestinationNameFa != "قهرمانان" {
		t.Errorf("destination = %q / %q", plan.DestinationName, plan.DestinationNameFa)
	}
	for _, s := range plan.Steps {
		if s.FromName == "" || s.FromNameFa == "" || s.ToName == "" || s.ToNameFa == "" ||
			s.LineName == "" || s.LineNameFa == "" || s.Direction == "" || s.DirectionFa == "" {
			t.Errorf("step %s -> %s is missing a name: %+v", s.From, s.To, s)
		}
	}
	last := plan.Steps[len(plan.Steps)-1]
	if last.LineNameFa != "خط ۲" || last.DirectionFa != "به سمت قهرمانان" {
		t.Errorf("last step = %q / %q, want خط ۲ / به سمت قهرمانان", last.LineNameFa, last.DirectionFa)
	}
}

func TestGeoJSONSkipsUnlocatedStations(t *testing.T) {
	for _, fc := range []models.GeoJSONFeatureCollection{NetworkGeoJSON(""), NetworkGeoJSON("line4"), StationsGeoJSON("")} {
		for _, f := range fc.Features {
			if f.Properties["kind"] == "station" {
				if c, ok := f.Geometry.Coordinates.([2]float64); ok && c == [2]float64{0, 0} {
					t.Errorf("feature %s has zero coordinates", f.ID)
				}
			}
		}
	}
	line4 := NetworkGeoJSON("line4")
	for _, f := range line4.Features {
		if f.Properties["kind"] == "line" && f.Properties["located"].(int) < 2 {
			t.Errorf("line4 LineString emitted with %v located stations", f.Properties["located"])
		}
	}
	if got := len(NetworkGeoJSON("line3").Features); got != 9 {
		t.Errorf("line3 GeoJSON has %d features, want 1 line + 8 stations", got)
	}
}

func TestPlanJourneyFromCoordinates(t *testing.T) {
	origin, _ := store.StationByID("L1-02")
	dest, _ := store.StationByID("L1-18")

	resp, err := PlanJourney(
		CoordEndpoint(origin.Lat+0.002, origin.Lon),
		CoordEndpoint(dest.Lat, dest.Lon+0.002),
		TripOptions{}, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if resp.WalkToOrigin == nil || resp.WalkFromDest == nil {
		t.Fatal("a coordinate journey must report both walking legs")
	}
	if resp.WalkToOrigin.Minutes+resp.WalkFromDest.Minutes != resp.WalkMinutes {
		t.Errorf("walk legs %d+%d != walk_minutes %d",
			resp.WalkToOrigin.Minutes, resp.WalkFromDest.Minutes, resp.WalkMinutes)
	}
	if resp.WalkMinutes+resp.TotalMinutes != resp.DoorToDoorMinutes {
		t.Errorf("walk %d + ride %d != door-to-door %d",
			resp.WalkMinutes, resp.TotalMinutes, resp.DoorToDoorMinutes)
	}
}

// Nothing on the network is within a few metres of the middle of the ocean.
func TestPlanJourneyRejectsUnreachablePoints(t *testing.T) {
	if _, err := PlanJourney(CoordEndpoint(0, 0), StationEndpoint("L1-01"), TripOptions{}, 0); err == nil {
		t.Fatal("expected a refusal for a point with no station near it")
	}
}

// Both ends next to the same station means there is no ride to plan.
func TestPlanJourneyRejectsSameStation(t *testing.T) {
	s, _ := store.StationByID("L1-05")
	_, err := PlanJourney(CoordEndpoint(s.Lat, s.Lon), CoordEndpoint(s.Lat, s.Lon), TripOptions{}, 0)
	if err == nil || !strings.Contains(err.Error(), "closest to L1-05") {
		t.Fatalf("expected a same-station refusal, got %v", err)
	}
}

// --- GTFS -------------------------------------------------------------------

func gtfsTable(t *testing.T, z *zip.Reader, name string) []map[string]string {
	t.Helper()
	for _, f := range z.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		defer rc.Close()
		raw, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		records, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(records) < 2 {
			t.Fatalf("%s: no rows", name)
		}
		out := make([]map[string]string, 0, len(records)-1)
		for _, rec := range records[1:] {
			row := map[string]string{}
			for i, h := range records[0] {
				if i < len(rec) {
					row[h] = rec[i]
				}
			}
			out = append(out, row)
		}
		return out
	}
	t.Fatalf("%s missing from the feed", name)
	return nil
}

// Every ID a GTFS consumer follows must resolve, and the times on a trip must
// run forwards. A feed that fails either is rejected wholesale by the tools
// that would consume it.
func TestGTFSFeedIsInternallyConsistent(t *testing.T) {
	feed := GTFSFeed()
	if len(feed) == 0 {
		t.Fatal("empty feed")
	}
	z, err := zip.NewReader(bytes.NewReader(feed), int64(len(feed)))
	if err != nil {
		t.Fatal(err)
	}

	stops := map[string]bool{}
	for _, r := range gtfsTable(t, z, "stops.txt") {
		stops[r["stop_id"]] = true
	}
	routes := map[string]bool{}
	for _, r := range gtfsTable(t, z, "routes.txt") {
		routes[r["route_id"]] = true
	}
	services := map[string]bool{}
	for _, r := range gtfsTable(t, z, "calendar.txt") {
		services[r["service_id"]] = true
	}
	shapes := map[string]bool{}
	for _, r := range gtfsTable(t, z, "shapes.txt") {
		shapes[r["shape_id"]] = true
	}

	trips := map[string]bool{}
	for _, r := range gtfsTable(t, z, "trips.txt") {
		trips[r["trip_id"]] = true
		if !routes[r["route_id"]] {
			t.Errorf("trip %s references unknown route %s", r["trip_id"], r["route_id"])
		}
		if !services[r["service_id"]] {
			t.Errorf("trip %s references unknown service %s", r["trip_id"], r["service_id"])
		}
		if !shapes[r["shape_id"]] {
			t.Errorf("trip %s references unknown shape %s", r["trip_id"], r["shape_id"])
		}
	}

	last := map[string]string{}
	for _, r := range gtfsTable(t, z, "stop_times.txt") {
		if !trips[r["trip_id"]] {
			t.Errorf("stop_time references unknown trip %s", r["trip_id"])
		}
		if !stops[r["stop_id"]] {
			t.Errorf("stop_time references unknown stop %s", r["stop_id"])
		}
		if prev, ok := last[r["trip_id"]]; ok && r["arrival_time"] < prev {
			t.Errorf("trip %s goes backwards in time: %s after %s", r["trip_id"], r["arrival_time"], prev)
		}
		last[r["trip_id"]] = r["arrival_time"]
	}
}

// A GTFS feed asserts that service runs. Line 2 runs on weekdays only, so the
// feed must carry its weekday trips and no holiday trips — a holiday trip would
// route riders onto a train that does not exist.
func TestGTFSFeedLineTwoIsWeekdayOnly(t *testing.T) {
	feed := GTFSFeed()
	z, err := zip.NewReader(bytes.NewReader(feed), int64(len(feed)))
	if err != nil {
		t.Fatal(err)
	}
	stops := 0
	for _, r := range gtfsTable(t, z, "stops.txt") {
		if strings.HasPrefix(r["stop_id"], "L2-") {
			stops++
		}
	}
	if stops == 0 {
		t.Fatal("line 2 is operational and must be in the feed")
	}
	weekday, holiday := 0, 0
	for _, r := range gtfsTable(t, z, "trips.txt") {
		if r["route_id"] != "line2" {
			continue
		}
		switch r["service_id"] {
		case gtfsServiceWeekday:
			weekday++
		case gtfsServiceHoliday:
			holiday++
		}
	}
	// 19 departures from Ghahremanan and 18 from Imam Hossein.
	if weekday != 37 {
		t.Errorf("line 2 weekday trips = %d, want 37", weekday)
	}
	if holiday != 0 {
		t.Errorf("line 2 has %d holiday trips but does not run on holidays", holiday)
	}
}

// A period pass or a multi-trip card is not the price of one ride. Quoting one
// in fare_attributes would have a fare engine charge a month's travel for a
// single journey.
func TestGTFSFaresArePerJourneyOnly(t *testing.T) {
	feed := GTFSFeed()
	z, err := zip.NewReader(bytes.NewReader(feed), int64(len(feed)))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range gtfsTable(t, z, "fare_attributes.txt") {
		switch r["fare_id"] {
		case "monthly", "10trip", "return", "student", "elderly", "disabled":
			t.Errorf("%s is not a single-journey fare and must not be exported", r["fare_id"])
		}
	}
}

// The archive is cached against the store generation, and its entries carry a
// fixed timestamp, so repeated calls must hand back identical bytes — otherwise
// the ETag changes on every request and no client can cache it.
func TestGTFSFeedIsStable(t *testing.T) {
	if !bytes.Equal(GTFSFeed(), GTFSFeed()) {
		t.Error("two calls produced different archives")
	}
	before := store.Generation()
	if err := store.Build(); err != nil {
		t.Fatal(err)
	}
	if store.Generation() == before {
		t.Fatal("store.Build did not advance the generation")
	}
	if len(GTFSFeed()) == 0 {
		t.Error("feed did not rebuild after the store changed")
	}
}

// A station where two lines meet must carry the connection; no other station may.
func TestLineStationsCarryConnections(t *testing.T) {
	for _, tc := range []struct {
		lineID    string
		atStation string
		toLine    string
		toStation string
	}{
		{"line2", "L2-06", "line1", "L1-12"},
		{"line1", "L1-12", "line2", "L2-06"},
	} {
		stations := LineStations(tc.lineID)
		if len(stations) == 0 {
			t.Fatalf("%s returned no stations", tc.lineID)
		}

		found := false
		for _, s := range stations {
			if s.ID != tc.atStation {
				if len(s.Connections) > 0 {
					t.Errorf("%s: %s is not an interchange but carries connections", tc.lineID, s.ID)
				}
				continue
			}
			found = true
			if len(s.Connections) != 1 {
				t.Fatalf("%s: expected one connection at %s, got %d", tc.lineID, s.ID, len(s.Connections))
			}
			c := s.Connections[0]
			if c.LineID != tc.toLine || c.ToStationID != tc.toStation {
				t.Errorf("%s at %s connects to %s/%s, want %s/%s",
					tc.lineID, s.ID, c.LineID, c.ToStationID, tc.toLine, tc.toStation)
			}
			if c.StationID != tc.atStation {
				t.Errorf("connection station_id = %s, want the station it hangs off (%s)", c.StationID, tc.atStation)
			}
		}
		if !found {
			t.Errorf("%s does not contain %s", tc.lineID, tc.atStation)
		}
	}
}

// The station fields must stay at the top level, so the payload keeps its original shape.
func TestLineStationsKeepTheirOriginalShape(t *testing.T) {
	stations := LineStations("line1")
	raw := store.StationsOnLine("line1")
	if len(stations) != len(raw) {
		t.Fatalf("got %d stations, want %d", len(stations), len(raw))
	}
	for i := range raw {
		sameJSON(t, "station "+raw[i].ID, stations[i].RichStation, raw[i])
	}

	blob, err := json.Marshal(stations[0])
	if err != nil {
		t.Fatal(err)
	}
	var flat map[string]any
	if err := json.Unmarshal(blob, &flat); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"id", "line_id", "order", "name", "name_en", "lat", "lon"} {
		if _, ok := flat[field]; !ok {
			t.Errorf("%q is missing from the payload; the station must not be nested", field)
		}
	}
	if _, ok := flat["connections"]; ok {
		t.Error("a station with no connections should omit the field entirely")
	}
}
