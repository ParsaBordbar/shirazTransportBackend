package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"
)

const (
	calendarTTL = 180 * 24 * time.Hour // ~6 months

	calendarYearsBehind = 1
	calendarYearsAhead  = 1
)

func dayKey(t time.Time) string { return t.Format("2006-01-02") }

type calendarCacheState struct {
	mu       sync.RWMutex
	holidays map[string][]string
	// sorted is holidays as date-ordered records, built when the map is replaced,
	// since /calendar/today and the GTFS feed ask for them on every call.
	sorted     []models.Holiday
	years      []int
	fetchedAt  time.Time
	lastErr    string
	generation uint64
}

var calendarCache calendarCacheState

// cityNow is the current time in the city being served.
func cityNow() time.Time { return time.Now().In(configs.City.Location()) }

// ErrNoJalaliCalendar answers the Jalali views for a city that does not use them.
var ErrNoJalaliCalendar = errors.New("this city does not use the Jalali calendar")

// StartHolidayCache warms the holiday calendar in the background and refreshes it every six months.
// It returns immediately; a cold cache reports every day as an ordinary weekday.
func StartHolidayCache() {
	if !configs.City.UsesJalali() {
		log.Printf("holiday calendar: no holiday source for a %s city, every day will use the weekday timetable", configs.City.Calendar)
		return
	}
	if configs.Env.CalendarAPI == "" {
		log.Print("holiday calendar: CALANDER_API not set, every day will use the weekday timetable")
		return
	}
	keepFresh("holiday calendar", calendarTTL, refreshHolidayCache)
}

// refreshHolidayCache loads the years around today. It returns an error when any
// year failed, even though the others are stored, so keepFresh retries: a next year
// that is not published yet would otherwise leave no holidays after Nowruz until
// the six-month refresh. Holidays already known for a failed year are kept.
func refreshHolidayCache() error {
	jy, _, _ := utils.JalaliOf(cityNow())

	merged := map[string][]string{}
	var loaded []int
	var firstErr error

	for y := jy - calendarYearsBehind; y <= jy+calendarYearsAhead; y++ {
		months, err := fetchCalendarYear(y)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, m := range months {
			for _, e := range m.Events {
				if !e.IsHoliday {
					continue
				}
				key, err := gregorianKey(e.MDate)
				if err != nil {
					continue
				}
				merged[key] = appendOccasion(merged[key], e.Text)
			}
		}
		loaded = append(loaded, y)
	}

	calendarCache.mu.Lock()
	defer calendarCache.mu.Unlock()

	if firstErr != nil {
		calendarCache.lastErr = firstErr.Error()
	} else {
		calendarCache.lastErr = ""
	}
	if len(loaded) == 0 {
		return firstErr
	}

	if firstErr != nil {
		for date, occasions := range calendarCache.holidays {
			if _, ok := merged[date]; !ok {
				merged[date] = occasions
			}
		}
		for _, y := range calendarCache.years {
			if !slices.Contains(loaded, y) {
				loaded = append(loaded, y)
			}
		}
		slices.Sort(loaded)
	}

	calendarCache.replace(merged, loaded, time.Now())
	log.Printf("holiday calendar: %d holidays across years %v", len(merged), loaded)
	return firstErr
}

// replace installs a new holiday index. The caller holds mu.
func (c *calendarCacheState) replace(holidays map[string][]string, years []int, at time.Time) {
	c.holidays = holidays
	c.sorted = sortedHolidays(holidays)
	c.years = years
	c.fetchedAt = at
	c.generation++
}

// jalaliLabel is a date as YYYY/MM/DD in the Jalali calendar, or empty for a city
// that does not use it, which drops the field from the response.
func jalaliLabel(t time.Time) string {
	if !configs.City.UsesJalali() {
		return ""
	}
	jy, jm, jd := utils.JalaliOf(t)
	return fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd)
}

func sortedHolidays(holidays map[string][]string) []models.Holiday {
	out := make([]models.Holiday, 0, len(holidays))
	for date, occasions := range holidays {
		t, err := time.ParseInLocation("2006-01-02", date, configs.City.Location())
		if err != nil {
			continue
		}
		out = append(out, models.Holiday{
			Date:      date,
			JalaliDMY: jalaliLabel(t),
			Occasions: occasions,
			Weekday:   t.Weekday().String(),
		})
	}
	slices.SortFunc(out, func(a, b models.Holiday) int { return strings.Compare(a.Date, b.Date) })
	return out
}

func fetchCalendarYear(jy int) ([]models.CalendarMonth, error) {
	url := fmt.Sprintf("%s/api/%d/index.json", configs.Env.CalendarAPI, jy)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("calendar %d returned HTTP %d", jy, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseCalendarYear(body, jy)
}

func parseCalendarYear(body []byte, jy int) ([]models.CalendarMonth, error) {
	var doc map[string][]models.CalendarMonth
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("calendar %d: %w", jy, err)
	}
	months, ok := doc[fmt.Sprint(jy)]
	if !ok {
		for _, v := range doc {
			months = v
			ok = true
			break
		}
	}
	if !ok || len(months) == 0 {
		return nil, fmt.Errorf("calendar %d: no months in document", jy)
	}
	return months, nil
}

func gregorianKey(mDate string) (string, error) {
	t, err := time.Parse("2006/01/02", strings.TrimSpace(mDate))
	if err != nil {
		return "", err
	}
	return t.Format("2006-01-02"), nil
}

func appendOccasion(list []string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return list
	}
	for _, existing := range list {
		if existing == text {
			return list
		}
	}
	return append(list, text)
}

// HolidayOn reports whether a date is an official public holiday and what it marks.
func HolidayOn(t time.Time) (bool, []string) {
	calendarCache.mu.RLock()
	defer calendarCache.mu.RUnlock()
	occ, ok := calendarCache.holidays[dayKey(t)]
	if !ok {
		return false, nil
	}
	return true, append([]string(nil), occ...)
}

// ServiceOn describes which timetable runs on a date and why.
func ServiceOn(t time.Time) models.ServiceDay {
	holiday, occasions := HolidayOn(t)

	day := models.ServiceDay{
		Date:      dayKey(t),
		Jalali:    jalaliLabel(t),
		Weekday:   t.Weekday().String(),
		Service:   serviceLabel(holiday),
		Holiday:   holiday,
		Occasions: occasions,
		Source:    "calendar",
	}
	if !CalendarLoaded() {
		day.Source = "assumed"
	}
	day.ClosedLines = closedLinesFor(holiday)
	day.Closed = !timetableExistsFor(holiday)
	return day
}

// closedLinesFor lists the lines that publish a timetable but not for this
// service day. Line 2 shuts on public holidays; Line 1 runs a reduced table.
func closedLinesFor(holiday bool) []string {
	var closed []string
	for _, id := range configs.TimetabledLines() {
		if _, _, err := lineTimetable(id, true, holiday); errors.Is(err, errLineClosed) {
			closed = append(closed, id)
		}
	}
	return closed
}

// timetableExistsFor reports whether any line runs on the service day.
func timetableExistsFor(holiday bool) bool {
	for _, id := range configs.TimetabledLines() {
		if _, _, err := lineTimetable(id, true, holiday); err == nil {
			return true
		}
	}
	return false
}

// CalendarLoaded reports whether a calendar has actually been fetched.
func CalendarLoaded() bool {
	calendarCache.mu.RLock()
	defer calendarCache.mu.RUnlock()
	return calendarCache.holidays != nil
}

// CalendarGeneration changes whenever the holiday index is replaced.
func CalendarGeneration() uint64 {
	calendarCache.mu.RLock()
	defer calendarCache.mu.RUnlock()
	return calendarCache.generation
}

// Holidays lists the cached holidays in date order; jalaliYear of 0 means every
// cached year. The records are shared and must be treated as read-only.
func Holidays(jalaliYear int) []models.Holiday {
	calendarCache.mu.RLock()
	sorted := calendarCache.sorted
	calendarCache.mu.RUnlock()

	if jalaliYear == 0 {
		if sorted == nil {
			return []models.Holiday{}
		}
		return sorted
	}
	prefix := fmt.Sprintf("%04d/", jalaliYear)
	out := make([]models.Holiday, 0, 32)
	for _, h := range sorted {
		if strings.HasPrefix(h.JalaliDMY, prefix) {
			out = append(out, h)
		}
	}
	return out
}

// MonthView renders one Jalali month for a calendar UI, including the leading blanks for a grid.
func MonthView(jy, jm int) (*models.CalendarMonthView, error) {
	if !configs.City.UsesJalali() {
		return nil, ErrNoJalaliCalendar
	}
	if jm < 1 || jm > 12 {
		return nil, fmt.Errorf("month must be between 1 and 12, got %d", jm)
	}
	if jy < 1300 || jy > 1500 {
		return nil, fmt.Errorf("jalali year %d is out of range", jy)
	}

	days := utils.JalaliMonthDays(jy, jm)
	if days == 0 {
		return nil, fmt.Errorf("could not determine the length of %04d/%02d", jy, jm)
	}

	loc := configs.City.Location()
	today := dayKey(time.Now().In(loc))
	fa, en := utils.JalaliMonthName(jm)

	view := &models.CalendarMonthView{
		JalaliYear:  jy,
		JalaliMonth: jm,
		MonthName:   fa,
		MonthNameEn: en,
		Days:        make([]models.CalendarDay, 0, days),
	}

	for d := 1; d <= days; d++ {
		gy, gm, gd := utils.JalaliToGregorian(jy, jm, d)
		t := time.Date(gy, time.Month(gm), gd, 12, 0, 0, 0, loc)
		holiday, occasions := HolidayOn(t)
		if holiday {
			view.Holidays++
		}
		view.Days = append(view.Days, models.CalendarDay{
			Date:      dayKey(t),
			JalaliDay: d,
			Weekday:   t.Weekday().String(),
			Holiday:   holiday,
			Occasions: occasions,
			Today:     dayKey(t) == today,
		})
	}

	first := view.Days[0]
	last := view.Days[len(view.Days)-1]
	view.StartsOn = first.Date
	view.EndsOn = last.Date

	firstTime, _ := time.ParseInLocation("2006-01-02", first.Date, loc)
	view.LeadingBlanks = (int(firstTime.Weekday()) + 1) % 7

	lastTime, _ := time.ParseInLocation("2006-01-02", last.Date, loc)
	view.GregorianSpan = firstTime.Format("2 January 2006") + " – " + lastTime.Format("2 January 2006")

	return view, nil
}

// CurrentJalaliMonth returns the Jalali year and month in the city right now.
func CurrentJalaliMonth() (jy, jm int) {
	y, m, _ := utils.JalaliOf(cityNow())
	return y, m
}

// CalendarCacheStatus reports what the cache holds, mirroring the OSM one.
func CalendarCacheStatus() models.CalendarStatus {
	calendarCache.mu.RLock()
	defer calendarCache.mu.RUnlock()

	st := models.CalendarStatus{
		Configured: configs.Env.CalendarAPI != "",
		Loaded:     calendarCache.holidays != nil,
		Holidays:   len(calendarCache.holidays),
		Years:      append([]int(nil), calendarCache.years...),
		Source:     configs.Env.CalendarAPI,
		LastError:  calendarCache.lastErr,
	}
	if !calendarCache.fetchedAt.IsZero() {
		st.FetchedAt = calendarCache.fetchedAt.UTC().Format(time.RFC3339)
		st.AgeSeconds = int64(time.Since(calendarCache.fetchedAt).Seconds())
		st.RefreshAfter = calendarCache.fetchedAt.Add(calendarTTL).UTC().Format(time.RFC3339)
	}
	return st
}

const (
	statusBeforeService = "before_service"
	statusInService     = "in_service"
	statusAfterService  = "after_service"
	statusClosed        = "closed"
)

var persianWeekdays = map[time.Weekday]string{
	time.Saturday:  "شنبه",
	time.Sunday:    "یکشنبه",
	time.Monday:    "دوشنبه",
	time.Tuesday:   "سه\u200cشنبه",
	time.Wednesday: "چهارشنبه",
	time.Thursday:  "پنجشنبه",
	time.Friday:    "جمعه",
}

// TodayStatus reports the service day, the current service window and the next holiday.
func TodayStatus(now time.Time) models.TodayStatus {
	day := ServiceOn(now)

	st := models.TodayStatus{
		ServiceDay: day,
		Now:        now.Format(clockLayout),
		Timezone:   now.Location().String(),
		Status:     statusClosed,
	}
	if configs.City.UsesJalali() {
		_, jm, _ := utils.JalaliOf(now)
		st.WeekdayFa = persianWeekdays[now.Weekday()]
		st.MonthName, st.MonthNameEn = utils.JalaliMonthName(jm)
	}

	if next := nextHolidayAfter(now); next != nil {
		st.NextHoliday = next
	}

	if day.Closed {
		return st
	}

	first, last, ok := networkServiceWindow(day.Holiday)
	if !ok {
		st.Status = statusClosed
		return st
	}
	st.FirstTrain = first.Format(clockLayout)
	st.LastTrain = last.Format(clockLayout)

	clock, err := time.Parse(clockLayout, now.Format(clockLayout))
	if err != nil {
		return st
	}

	switch {
	case clock.Before(first):
		st.Status = statusBeforeService
		mins := int(first.Sub(clock).Minutes())
		st.MinutesUntilOpen = &mins
	case clock.After(last):
		st.Status = statusAfterService
	default:
		st.Status = statusInService
		st.OpenNow = true
		mins := int(last.Sub(clock).Minutes())
		st.MinutesUntilClose = &mins
	}
	return st
}

// networkServiceWindow spans every line that runs on the service day, from
// the earliest first train to the latest last train.
func networkServiceWindow(holiday bool) (first, last time.Time, ok bool) {
	for _, id := range configs.TimetabledLines() {
		for _, forward := range []bool{true, false} {
			table, _, err := lineTimetable(id, forward, holiday)
			if err != nil {
				continue
			}
			for _, tr := range table {
				start, errS := time.Parse(clockLayout, tr.Start)
				end, errE := time.Parse(clockLayout, tr.End)
				if errS != nil || errE != nil {
					continue
				}
				if !ok || start.Before(first) {
					first = start
				}
				if !ok || end.After(last) {
					last = end
				}
				ok = true
			}
		}
	}
	return first, last, ok
}

func nextHolidayAfter(now time.Time) *models.UpcomingHoliday {
	today := dayKey(now)
	sorted := Holidays(0)
	i := sort.Search(len(sorted), func(i int) bool { return sorted[i].Date > today })
	if i == len(sorted) {
		return nil
	}
	h := sorted[i]
	t, err := time.Parse("2006-01-02", h.Date)
	if err != nil {
		return nil
	}
	// Counted between UTC midnights, so a daylight-saving change in between
	// cannot lose a day to a 23-hour difference.
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return &models.UpcomingHoliday{Holiday: h, DaysAway: int(t.Sub(midnight).Hours() / 24)}
}
