package services

import (
	"os"
	"testing"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/utils"
)

func loadFixtureCalendar(t *testing.T) {
	t.Helper()

	raw, err := os.ReadFile("testdata/calendar-1405.json")
	if err != nil {
		t.Fatal(err)
	}
	months, err := parseCalendarYear(raw, 1405)
	if err != nil {
		t.Fatal(err)
	}

	merged := map[string][]string{}
	for _, m := range months {
		for _, e := range m.Events {
			if !e.IsHoliday {
				continue
			}
			key, err := gregorianKey(e.MDate)
			if err != nil {
				t.Fatalf("bad mDate %q: %v", e.MDate, err)
			}
			merged[key] = appendOccasion(merged[key], e.Text)
		}
	}

	calendarCache.mu.Lock()
	prev, prevYears, prevAt := calendarCache.holidays, calendarCache.years, calendarCache.fetchedAt
	calendarCache.replace(merged, []int{1405}, time.Now())
	calendarCache.mu.Unlock()

	t.Cleanup(func() {
		calendarCache.mu.Lock()
		calendarCache.replace(prev, prevYears, prevAt)
		calendarCache.mu.Unlock()
	})
}

func tehranDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation("2006-01-02", s, configs.City.Location())
	if err != nil {
		t.Fatal(err)
	}
	return d.Add(12 * time.Hour)
}

// The year document is the source of truth, not events.json, which covers one month.
func TestParseCalendarYear(t *testing.T) {
	raw, err := os.ReadFile("testdata/calendar-1405.json")
	if err != nil {
		t.Fatal(err)
	}
	months, err := parseCalendarYear(raw, 1405)
	if err != nil {
		t.Fatal(err)
	}
	if len(months) == 0 {
		t.Fatal("no months parsed")
	}
	for _, m := range months {
		if m.Header.Jalali == "" {
			t.Error("a month came back with no Jalali header")
		}
		for _, e := range m.Events {
			if e.MDate == "" || e.JDate == "" {
				t.Errorf("event %q is missing a date", e.Text)
			}
		}
	}
}

// Nowruz must resolve to the holiday timetable, with its occasion, from a calendar lookup.
func TestHolidayLookup(t *testing.T) {
	loadFixtureCalendar(t)

	nowruz := tehranDate(t, "2026-03-21")
	holiday, occasions := HolidayOn(nowruz)
	if !holiday {
		t.Fatal("2026-03-21 (1 Farvardin) should be a public holiday")
	}
	if len(occasions) == 0 {
		t.Error("a holiday should say what it marks")
	}

	day := ServiceOn(nowruz)
	if day.Service != "holiday" || !day.Holiday {
		t.Errorf("service on Nowruz = %+v, want the holiday timetable", day)
	}
	if day.Closed {
		t.Error("a public holiday runs a reduced timetable, it does not close the network")
	}
	if day.Source != "calendar" {
		t.Errorf("source = %q, want a calendar lookup", day.Source)
	}
}

// Friday is an ordinary service day; only calendar-marked dates switch the timetable.
func TestFridayIsNotAHoliday(t *testing.T) {
	loadFixtureCalendar(t)

	friday := tehranDate(t, "2026-04-03")
	if friday.Weekday() != time.Friday {
		t.Fatalf("test date is a %s, not a Friday", friday.Weekday())
	}
	day := ServiceOn(friday)
	if day.Holiday || day.Service != "weekday" {
		t.Errorf("Friday = %+v, want ordinary weekday service", day)
	}
}

// An explicit ?holiday= still wins, and is reported as an override rather than a lookup.
func TestServiceOverrideIsMarked(t *testing.T) {
	loadFixtureCalendar(t)

	ordinary := ServiceOn(tehranDate(t, "2026-04-07"))
	forced := overrideService(ordinary, true)
	if !forced.Holiday || forced.Service != "holiday" {
		t.Errorf("override = %+v, want the holiday timetable", forced)
	}
	if forced.Source != "override" {
		t.Errorf("source = %q, want %q", forced.Source, "override")
	}
}

// A cold cache must answer weekday service, marked as assumed rather than looked up.
func TestColdCacheFallsBackToWeekday(t *testing.T) {
	calendarCache.mu.Lock()
	prev, prevYears, prevAt := calendarCache.holidays, calendarCache.years, calendarCache.fetchedAt
	calendarCache.replace(nil, nil, time.Time{})
	calendarCache.mu.Unlock()
	defer func() {
		calendarCache.mu.Lock()
		calendarCache.replace(prev, prevYears, prevAt)
		calendarCache.mu.Unlock()
	}()

	day := ServiceOn(tehranDate(t, "2026-03-21"))
	if day.Holiday || day.Service != "weekday" {
		t.Errorf("cold cache = %+v, want weekday service", day)
	}
	if day.Source != "assumed" {
		t.Errorf("source = %q; a cold cache must not claim a calendar lookup", day.Source)
	}
}

// Every day must be present, in order, with a date that round-trips back to the same Jalali day.
func TestMonthViewIsRenderable(t *testing.T) {
	loadFixtureCalendar(t)

	view, err := MonthView(1405, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Days) != 31 {
		t.Errorf("Farvardin has 31 days, got %d", len(view.Days))
	}
	if view.MonthName == "" || view.MonthNameEn == "" {
		t.Error("a month view must be labelled in both languages")
	}
	if view.LeadingBlanks < 0 || view.LeadingBlanks > 6 {
		t.Errorf("leading_blanks = %d, must fit a 7-column grid", view.LeadingBlanks)
	}
	if view.Holidays == 0 {
		t.Error("Farvardin 1405 contains Nowruz and should report holidays")
	}

	for i, d := range view.Days {
		if d.JalaliDay != i+1 {
			t.Fatalf("day %d is out of order: jalali_day = %d", i, d.JalaliDay)
		}
		g, err := time.ParseInLocation("2006-01-02", d.Date, configs.City.Location())
		if err != nil {
			t.Fatalf("day %d has an unparsable date %q", i, d.Date)
		}
		jy, jm, jd := utils.JalaliOf(g)
		if jy != 1405 || jm != 1 || jd != d.JalaliDay {
			t.Errorf("%s converts back to %04d/%02d/%02d, not 1405/01/%02d", d.Date, jy, jm, jd, d.JalaliDay)
		}
	}

	if _, err := MonthView(1405, 13); err == nil {
		t.Error("month 13 should be rejected")
	}
}

// Esfand is 29 or 30 days depending on the leap year; getting it wrong shifts every Nowruz.
func TestEsfandLength(t *testing.T) {
	for _, tc := range []struct{ year, want int }{
		{1403, 30}, // leap
		{1404, 29},
		{1405, 29},
	} {
		if got := utils.JalaliMonthDays(tc.year, 12); got != tc.want {
			t.Errorf("Esfand %d = %d days, want %d", tc.year, got, tc.want)
		}
	}
}

// Each holiday must be a pair of GTFS exceptions: removed from weekday, added to holiday.
func TestGTFSCalendarDatesPairEveryHoliday(t *testing.T) {
	loadFixtureCalendar(t)

	rows := gtfsCalendarDates()
	if len(rows) < 2 {
		t.Skip("no future holidays in the fixture to export")
	}
	removed := map[string]bool{}
	added := map[string]bool{}
	for _, r := range rows[1:] {
		switch {
		case r[0] == gtfsServiceWeekday && r[2] == "2":
			removed[r[1]] = true
		case r[0] == gtfsServiceHoliday && r[2] == "1":
			added[r[1]] = true
		default:
			t.Errorf("unexpected exception row %v", r)
		}
	}
	for date := range added {
		if !removed[date] {
			t.Errorf("%s adds holiday service without removing weekday service", date)
		}
	}
	for date := range removed {
		if !added[date] {
			t.Errorf("%s removes weekday service without adding holiday service", date)
		}
	}
}

// Each service window must set exactly the countdown that applies to it.
func TestTodayStatusServiceWindow(t *testing.T) {
	loadFixtureCalendar(t)

	first, last, ok := networkServiceWindow(false)
	if !ok {
		t.Fatal("line 1 has a weekday timetable; the service window must resolve")
	}

	day := "2026-04-07"
	cases := []struct {
		clock      string
		wantStatus string
		wantOpen   bool
	}{
		{first.Add(-30 * time.Minute).Format(clockLayout), statusBeforeService, false},
		{first.Add(2 * time.Hour).Format(clockLayout), statusInService, true},
		{last.Add(30 * time.Minute).Format(clockLayout), statusAfterService, false},
	}

	for _, tc := range cases {
		at, err := time.ParseInLocation("2006-01-02 15:04", day+" "+tc.clock, configs.City.Location())
		if err != nil {
			t.Fatal(err)
		}
		st := TodayStatus(at)

		if st.Status != tc.wantStatus {
			t.Errorf("at %s: status = %q, want %q", tc.clock, st.Status, tc.wantStatus)
		}
		if st.OpenNow != tc.wantOpen {
			t.Errorf("at %s: open_now = %v, want %v", tc.clock, st.OpenNow, tc.wantOpen)
		}
		if st.FirstTrain == "" || st.LastTrain == "" {
			t.Errorf("at %s: the service window must be reported", tc.clock)
		}

		switch tc.wantStatus {
		case statusBeforeService:
			if st.MinutesUntilOpen == nil || *st.MinutesUntilOpen <= 0 {
				t.Errorf("at %s: minutes_until_open = %v, want a positive count", tc.clock, st.MinutesUntilOpen)
			}
			if st.MinutesUntilClose != nil {
				t.Errorf("at %s: minutes_until_close must be omitted before service", tc.clock)
			}
		case statusInService:
			if st.MinutesUntilClose == nil || *st.MinutesUntilClose <= 0 {
				t.Errorf("at %s: minutes_until_close = %v, want a positive count", tc.clock, st.MinutesUntilClose)
			}
			if st.MinutesUntilOpen != nil {
				t.Errorf("at %s: minutes_until_open must be omitted during service", tc.clock)
			}
		case statusAfterService:
			if st.MinutesUntilOpen != nil || st.MinutesUntilClose != nil {
				t.Errorf("at %s: no countdown applies after the last train", tc.clock)
			}
		}
	}
}

// Today's status must agree with ServiceOn and use the holiday timetable's own window.
func TestTodayStatusOnAHoliday(t *testing.T) {
	loadFixtureCalendar(t)

	at, err := time.ParseInLocation("2006-01-02 15:04", "2026-03-21 09:00", configs.City.Location())
	if err != nil {
		t.Fatal(err)
	}
	st := TodayStatus(at)

	if !st.Holiday || st.Service != "holiday" {
		t.Fatalf("Nowruz should run the holiday timetable, got %+v", st.ServiceDay)
	}
	if len(st.Occasions) == 0 {
		t.Error("a holiday must say what it marks")
	}
	if st.WeekdayFa == "" || st.MonthName == "" {
		t.Error("today should be labelled in Persian as well")
	}
	sameJSON(t, "ServiceDay", st.ServiceDay, ServiceOn(at))

	holidayFirst, _, ok := networkServiceWindow(true)
	if !ok {
		t.Fatal("no holiday timetable")
	}
	if st.FirstTrain != holidayFirst.Format(clockLayout) {
		t.Errorf("first_train = %q, want the holiday timetable's %q",
			st.FirstTrain, holidayFirst.Format(clockLayout))
	}
}

// The next holiday must be strictly ahead and counted in calendar days from midnight.
func TestNextHolidayIsAhead(t *testing.T) {
	loadFixtureCalendar(t)

	at, err := time.ParseInLocation("2006-01-02 15:04", "2026-03-20 23:30", configs.City.Location())
	if err != nil {
		t.Fatal(err)
	}
	st := TodayStatus(at)
	if st.NextHoliday == nil {
		t.Fatal("Nowruz is the next day; it should be reported")
	}
	if st.NextHoliday.Date != "2026-03-21" {
		t.Errorf("next holiday = %s, want 2026-03-21", st.NextHoliday.Date)
	}
	if st.NextHoliday.DaysAway != 1 {
		t.Errorf("days_away = %d, want 1 even at 23:30", st.NextHoliday.DaysAway)
	}
}

// A cold cache has no holiday to look ahead to and must not invent one.
func TestNextHolidayAbsentOnColdCache(t *testing.T) {
	calendarCache.mu.Lock()
	prev, prevYears, prevAt := calendarCache.holidays, calendarCache.years, calendarCache.fetchedAt
	calendarCache.replace(nil, nil, time.Time{})
	calendarCache.mu.Unlock()
	defer func() {
		calendarCache.mu.Lock()
		calendarCache.replace(prev, prevYears, prevAt)
		calendarCache.mu.Unlock()
	}()

	if st := TodayStatus(cityNow()); st.NextHoliday != nil {
		t.Errorf("cold cache reported a next holiday: %+v", st.NextHoliday)
	}
}
