package utils

import "testing"

// Pinned against date pairs the calendar API itself publishes.
func TestJalaliRoundTripAgainstPublishedPairs(t *testing.T) {
	pairs := []struct {
		jy, jm, jd int
		gy, gm, gd int
	}{
		{1405, 1, 1, 2026, 3, 21}, // Nowruz
		{1405, 1, 13, 2026, 4, 2}, // Sizdah Bedar
		{1405, 3, 14, 2026, 6, 4},
		{1405, 6, 31, 2026, 9, 22},  // last day of a 31-day month
		{1405, 7, 1, 2026, 9, 23},   // first 30-day month
		{1405, 12, 29, 2027, 3, 20}, // last day of a common year
		{1404, 1, 1, 2025, 3, 21},
		{1403, 12, 30, 2025, 3, 20}, // leap year: Esfand has a 30th
		{1406, 1, 1, 2027, 3, 21},
	}

	for _, p := range pairs {
		gy, gm, gd := JalaliToGregorian(p.jy, p.jm, p.jd)
		if gy != p.gy || gm != p.gm || gd != p.gd {
			t.Errorf("JalaliToGregorian(%d/%d/%d) = %d/%d/%d, want %d/%d/%d",
				p.jy, p.jm, p.jd, gy, gm, gd, p.gy, p.gm, p.gd)
		}
		jy, jm, jd := GregorianToJalali(p.gy, p.gm, p.gd)
		if jy != p.jy || jm != p.jm || jd != p.jd {
			t.Errorf("GregorianToJalali(%d/%d/%d) = %d/%d/%d, want %d/%d/%d",
				p.gy, p.gm, p.gd, jy, jm, jd, p.jy, p.jm, p.jd)
		}
	}
}

// Every day of 1400-1410 must survive a round trip, which is what catches a boundary off-by-one.
func TestEveryDayRoundTrips(t *testing.T) {
	for jy := 1400; jy <= 1410; jy++ {
		for jm := 1; jm <= 12; jm++ {
			days := JalaliMonthDays(jy, jm)
			if days < 29 || days > 31 {
				t.Fatalf("JalaliMonthDays(%d, %d) = %d", jy, jm, days)
			}
			for jd := 1; jd <= days; jd++ {
				gy, gm, gd := JalaliToGregorian(jy, jm, jd)
				y, m, d := GregorianToJalali(gy, gm, gd)
				if y != jy || m != jm || d != jd {
					t.Fatalf("%d/%d/%d round-tripped to %d/%d/%d via %d-%02d-%02d",
						jy, jm, jd, y, m, d, gy, gm, gd)
				}
			}
		}
	}
}

// A Jalali year is 365 or 366 days; a wrong leap rule shows up as neither.
func TestYearLengths(t *testing.T) {
	for jy := 1400; jy <= 1410; jy++ {
		total := 0
		for jm := 1; jm <= 12; jm++ {
			total += JalaliMonthDays(jy, jm)
		}
		if total != 365 && total != 366 {
			t.Errorf("year %d has %d days", jy, total)
		}
	}
}

func TestMonthNames(t *testing.T) {
	fa, en := JalaliMonthName(1)
	if fa == "" || en != "Farvardin" {
		t.Errorf("month 1 = %q/%q", fa, en)
	}
	if fa, en := JalaliMonthName(13); fa != "" || en != "" {
		t.Errorf("month 13 should have no name, got %q/%q", fa, en)
	}
}
