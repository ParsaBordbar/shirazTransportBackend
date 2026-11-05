package services

import (
	"slices"
	"strings"
	"testing"

	"shiraztransport/internal/store"
)

// L1-12 and L2-06 are the two records of one interchange. Riding to it must not
// be billed as changing line: the rider is already there.
func TestRidingToAnInterchangeIsNotATransfer(t *testing.T) {
	plan, err := PlanTrip("L1-09", "L2-06")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Transfers != 0 || plan.TransferMinutes != 0 {
		t.Errorf("transfers = %d (%d min), want none", plan.Transfers, plan.TransferMinutes)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].Line != "line1" {
		t.Fatalf("steps = %+v, want one ride on line1", plan.Steps)
	}
	if plan.TotalMinutes != plan.RideMinutes {
		t.Errorf("total %d != ride %d", plan.TotalMinutes, plan.RideMinutes)
	}
	if plan.Fare == nil || plan.Fare.ID == "" {
		t.Errorf("a one-line ride should be quoted a single ticket, got %+v", plan.Fare)
	}
	if plan.Destination != "L2-06" {
		t.Errorf("destination = %q, want the requested record", plan.Destination)
	}
}

func TestStartingAtAnInterchangeBoardsTheOtherLineDirectly(t *testing.T) {
	plan, err := PlanTrip("L1-12", "L2-05")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Transfers != 0 {
		t.Errorf("transfers = %d, want 0", plan.Transfers)
	}
	if !slices.Equal(plan.LinesUsed, []string{"line2"}) {
		t.Errorf("lines used = %v, want only line2", plan.LinesUsed)
	}
	for _, step := range plan.Steps {
		if step.Stops == 0 {
			t.Errorf("zero-stop ride in the plan: %+v", step)
		}
	}

	// The phantom Line 1 step used to ask for a Line 1 train, so this would say
	// the last train had gone although the rider never needs Line 1.
	sched, err := ScheduleTrip(plan, "08:00", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sched.Steps) != 1 || sched.Steps[0].Line != "line2" {
		t.Errorf("scheduled steps = %+v, want one on line2", sched.Steps)
	}
}

func TestBothSidesOfAnInterchangeAreOneStation(t *testing.T) {
	_, err := PlanTrip("L1-12", "L2-06")
	if err == nil || !strings.Contains(err.Error(), "same station") {
		t.Fatalf("want a same-station refusal, got %v", err)
	}
}

// A genuine change of line in the middle of a route is still charged.
func TestChangingLineMidRouteIsStillATransfer(t *testing.T) {
	plan, err := PlanTrip("L1-09", "L2-05")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Transfers != 1 || plan.TransferMinutes != store.TransferMinutes() {
		t.Errorf("transfers = %d (%d min), want 1 (%d min)", plan.Transfers, plan.TransferMinutes, store.TransferMinutes())
	}
	if len(plan.Steps) != 2 {
		t.Errorf("steps = %d, want 2", len(plan.Steps))
	}
}

// Leaving at 23:58 with a 12-minute walk reaches the platform at 00:10 the next
// day. That is after the last train, not six hours before the first one.
func TestWalkPastMidnightMissesTheLastTrain(t *testing.T) {
	plan, err := PlanTrip("L1-13", "L1-01")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := ScheduleTrip(plan, "23:58", 12, false)
	if err != nil {
		t.Fatal(err)
	}
	if sched.ArriveAt != "" || !strings.Contains(sched.Note, "last train") {
		t.Errorf("want a last-train answer, got arrive=%q wait=%d note=%q", sched.ArriveAt, sched.WaitMinutes, sched.Note)
	}
}

// The calendar, not the caller, decides the timetable: Line 2 does not run on a
// public holiday, and /trip used to board riders onto it anyway unless they knew
// to pass holiday=true.
func TestScheduleTripOnAsksTheCalendar(t *testing.T) {
	loadFixtureCalendar(t)
	plan, err := PlanTrip("L2-01", "L2-03")
	if err != nil {
		t.Fatal(err)
	}

	holiday := tehranDate(t, firstHoliday(t))
	sched, err := ScheduleTripOn(plan, "08:00", 0, nil, holiday)
	if err != nil {
		t.Fatal(err)
	}
	if sched.Timetabled || sched.ArriveAt != "" {
		t.Errorf("line 2 on a holiday: want a closed answer, got %+v", sched)
	}
	if sched.Day == nil || !sched.Day.Holiday {
		t.Errorf("day = %+v, want the holiday reported", sched.Day)
	}

	force := false
	sched, err = ScheduleTripOn(plan, "08:00", 0, &force, holiday)
	if err != nil {
		t.Fatal(err)
	}
	if sched.ArriveAt == "" || sched.Day.Source != "override" {
		t.Errorf("forced weekday: want a timetabled override, got %+v", sched)
	}
}

func firstHoliday(t *testing.T) string {
	t.Helper()
	all := Holidays(0)
	if len(all) == 0 {
		t.Fatal("fixture calendar has no holidays")
	}
	return all[0].Date
}

func TestGTFSClockCountsPastMidnight(t *testing.T) {
	if got := gtfsClock(24*60 + 10); got != "24:10:00" {
		t.Errorf("gtfsClock = %q, want 24:10:00", got)
	}
	if got := gtfsClock(6*60 + 5); got != "06:05:00" {
		t.Errorf("gtfsClock = %q, want 06:05:00", got)
	}
}

// Both records of an interchange are candidates for a nearby coordinate. Whichever
// wins, the plan must name the platform the rider boards, not its twin.
func TestCoordinateJourneyNamesTheStationItBoards(t *testing.T) {
	s, _ := store.StationByID("L1-12")
	resp, err := PlanJourney(CoordEndpoint(s.Lat, s.Lon), StationEndpoint("L1-01"), TripOptions{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Origin != "L1-12" || resp.WalkToOrigin.StationID != "L1-12" || resp.Steps[0].From != "L1-12" {
		t.Errorf("origin %s, walk to %s, boards %s; want all L1-12", resp.Origin, resp.WalkToOrigin.StationID, resp.Steps[0].From)
	}
}
