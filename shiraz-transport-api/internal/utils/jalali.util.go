package utils

import "time"

var jalaliMonthNames = [12]string{
	"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
	"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
}

var jalaliMonthNamesEn = [12]string{
	"Farvardin", "Ordibehesht", "Khordad", "Tir", "Mordad", "Shahrivar",
	"Mehr", "Aban", "Azar", "Dey", "Bahman", "Esfand",
}

// JalaliMonthName returns the Persian and English names of a Jalali month (1-based).
func JalaliMonthName(month int) (fa, en string) {
	if month < 1 || month > 12 {
		return "", ""
	}
	return jalaliMonthNames[month-1], jalaliMonthNamesEn[month-1]
}

var jalaliBreaks = [...]int{
	-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210,
	1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178,
}

func jalCal(jy int) (gy, march, leap int) {
	gy = jy + 621
	leapJ := -14
	jp := jalaliBreaks[0]

	jump := 0
	for i := 1; i < len(jalaliBreaks); i++ {
		jm := jalaliBreaks[i]
		jump = jm - jp
		if jy < jm {
			break
		}
		leapJ += (jump/33)*8 + (jump%33)/4
		jp = jm
	}

	n := jy - jp
	leapJ += (n/33)*8 + (n%33+3)/4
	if jump%33 == 4 && jump-n == 4 {
		leapJ++
	}

	leapG := gy/4 - ((gy/100+1)*3)/4 - 150
	march = 20 + leapJ - leapG

	if jump-n < 6 {
		n = n - jump + ((jump+4)/33)*33
	}
	leap = ((n+1)%33 - 1) % 4
	if leap == -1 {
		leap = 4
	}
	return gy, march, leap
}

func gregorianToDay(gy, gm, gd int) int {
	d := ((gy+(gm-8)/6+100100)*1461)/4 +
		(153*((gm+9)%12)+2)/5 +
		gd - 34840408
	return d - ((gy+100100+(gm-8)/6)/100*3)/4 + 752
}

func dayToGregorian(jdn int) (gy, gm, gd int) {
	j := 4*jdn + 139361631
	j += ((4*jdn+183187720)/146097*3)/4*4 - 3908
	i := (j%1461/4)*5 + 308
	gd = (i%153)/5 + 1
	gm = (i/153)%12 + 1
	gy = j/1461 - 100100 + (8-gm)/6
	return gy, gm, gd
}

func jalaliToDay(jy, jm, jd int) int {
	gy, march, _ := jalCal(jy)
	return gregorianToDay(gy, 3, march) + (jm-1)*31 - jm/7*(jm-7) + jd - 1
}

func dayToJalali(jdn int) (jy, jm, jd int) {
	gy, _, _ := dayToGregorian(jdn)
	jy = gy - 621
	_, march, leap := jalCal(jy)
	firstDay := gregorianToDay(gy, 3, march)

	k := jdn - firstDay
	if k >= 0 {
		if k <= 185 {
			return jy, 1 + k/31, k%31 + 1
		}
		k -= 186
	} else {
		jy--
		k += 179
		if leap == 1 {
			k++
		}
	}
	return jy, 7 + k/30, k%30 + 1
}

// GregorianToJalali converts a Gregorian date to a Jalali one.
func GregorianToJalali(gy, gm, gd int) (jy, jm, jd int) {
	return dayToJalali(gregorianToDay(gy, gm, gd))
}

// JalaliToGregorian converts a Jalali date to a Gregorian one.
func JalaliToGregorian(jy, jm, jd int) (gy, gm, gd int) {
	return dayToGregorian(jalaliToDay(jy, jm, jd))
}

// JalaliOf returns the Jalali date of a time, in that time's own location.
func JalaliOf(t time.Time) (jy, jm, jd int) {
	return GregorianToJalali(t.Year(), int(t.Month()), t.Day())
}

// JalaliMonthDays returns the number of days in a Jalali month: 31, 30, or 29/30 for Esfand.
func JalaliMonthDays(jy, jm int) int {
	switch {
	case jm < 1 || jm > 12:
		return 0
	case jm <= 6:
		return 31
	case jm <= 11:
		return 30
	}
	return jalaliToDay(jy+1, 1, 1) - jalaliToDay(jy, 12, 1)
}

// JalaliDate is a date on the Jalali calendar.
type JalaliDate struct {
	Year  int
	Month int
	Day   int
}
