package services

import (
	"strings"
	"testing"
)

// The Line 2 timetable is transcribed from the operator's published poster
// (Shahrivar 1405): trains every 40 minutes, Ghahremanan → Imam Hossein
// 06:00–18:00, Imam Hossein → Ghahremanan 06:20–17:40, and no service on
// public holidays. These pin the transcription and the segment costs that
// place the intermediate stations on the same grid.
func TestLineTwoScheduleMatchesPoster(t *testing.T) {
	cases := []struct {
		origin, dest       string
		first, last        string
		firstArrive, count int
	}{
		// firstArrive is minutes after the first departure.
		{"L2-01", "L2-06", "06:00", "18:00", 12, 19}, // Ghahremanan → Imam Hossein
		{"L2-06", "L2-01", "06:20", "17:40", 12, 18}, // Imam Hossein → Ghahremanan
		{"L2-02", "L2-05", "06:03", "18:03", 5, 19},  // Shohadaye Adel Abad → Basij
		{"L2-05", "L2-06", "06:08", "18:08", 4, 19},  // Basij → Imam Hossein
		{"L2-06", "L2-05", "06:20", "17:40", 4, 18},  // Imam Hossein → Basij (arrives 06:24)
		{"L2-05", "L2-02", "06:24", "17:44", 5, 18},  // Basij → Adel Abad (arrives 06:29)
	}
	for _, c := range cases {
		resp, err := CalculateSchedule(c.origin, c.dest, false)
		if err != nil {
			t.Fatalf("%s → %s: %v", c.origin, c.dest, err)
		}
		if resp.HeadwayMinutes != 40 {
			t.Errorf("%s → %s: headway %d, want 40", c.origin, c.dest, resp.HeadwayMinutes)
		}
		if len(resp.Schedule) != c.count {
			t.Errorf("%s → %s: %d departures, want %d", c.origin, c.dest, len(resp.Schedule), c.count)
			continue
		}
		if got := resp.Schedule[0].Departure; got != c.first {
			t.Errorf("%s → %s: first train %s, want %s", c.origin, c.dest, got, c.first)
		}
		if got := resp.Schedule[len(resp.Schedule)-1].Departure; got != c.last {
			t.Errorf("%s → %s: last train %s, want %s", c.origin, c.dest, got, c.last)
		}
		if resp.TripDuration != c.firstArrive {
			t.Errorf("%s → %s: ride %d min, want %d", c.origin, c.dest, resp.TripDuration, c.firstArrive)
		}
	}
}

// Line 2 closes on public holidays. That is an answer, not an error: the
// stations exist, there is simply no train, and the response must say so.
func TestLineTwoClosedOnHolidays(t *testing.T) {
	resp, err := CalculateSchedule("L2-01", "L2-06", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Schedule) != 0 || resp.Note == "" {
		t.Errorf("expected an empty holiday schedule with a note, got %+v", resp)
	}

	next, err := NextTrains("L2-05", "08:00", true, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Departures) != 0 || next.Note == "" {
		t.Errorf("expected no holiday departures and a note, got %+v", next)
	}

	// Line 1 keeps running, so the network is open and only line 2 is closed.
	day := overrideService(ServiceOn(tehranDate(t, "2026-03-21")), true)
	if day.Closed {
		t.Error("line 1 runs on holidays, so the network is not closed")
	}
	if len(day.ClosedLines) != 1 || day.ClosedLines[0] != "line2" {
		t.Errorf("closed lines = %v, want [line2]", day.ClosedLines)
	}
	if wk := overrideService(day, false); len(wk.ClosedLines) != 0 {
		t.Errorf("no line is closed on a weekday, got %v", wk.ClosedLines)
	}
}

// Next trains at an intermediate Line 2 station list both directions on the
// poster's grid: Basij toward Imam Hossein at :08/:48, toward Ghahremanan at
// :24/:04.
func TestLineTwoNextTrainsBothDirections(t *testing.T) {
	next, err := NextTrains("L2-05", "08:00", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(next.Departures))
	for _, d := range next.Departures {
		got = append(got, d.Departure+" "+d.TowardID)
	}
	want := []string{"08:08 L2-06", "08:24 L2-01", "08:48 L2-06", "09:04 L2-01"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("departures = %v, want %v", got, want)
	}
}

// The interchange is one name on two lines. Each record must answer with its
// own line's trains; the Line 2 Imam Hossein must not inherit Line 1's
// 5-minute headway.
func TestInterchangeKeepsLinesApart(t *testing.T) {
	l2, err := NextTrains("L2-06", "08:00", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l2.Departures {
		if !strings.HasPrefix(d.TowardID, "L2-") {
			t.Errorf("L2-06 lists a line 1 departure: %+v", d)
		}
		if d.Departure != "08:20" && d.Departure != "09:00" {
			t.Errorf("L2-06 departure %s is off the 06:20 + 40n grid", d.Departure)
		}
	}
	l1, err := NextTrains("L1-12", "08:00", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l1.Departures {
		if !strings.HasPrefix(d.TowardID, "L1-") {
			t.Errorf("L1-12 lists a line 2 departure: %+v", d)
		}
	}
}

// A timetable between two lines is not a thing; that journey is /trip's.
func TestScheduleRejectsCrossLinePairs(t *testing.T) {
	if _, err := CalculateSchedule("L1-01", "L2-01", false); err == nil {
		t.Error("expected a refusal for stations on different lines")
	}
}
