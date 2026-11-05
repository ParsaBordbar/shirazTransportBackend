package models

// CalendarEvent is one entry from the upstream calendar; mDate is its Gregorian date.
type CalendarEvent struct {
	IsHoliday bool   `json:"isHoliday"`
	Text      string `json:"text"`
	JDate     string `json:"jDate"`
	MDate     string `json:"mDate"`
	JDay      string `json:"jDay"`
}

// CalendarHeader labels a month in all three calendars.
type CalendarHeader struct {
	Miladi string `json:"miladi"`
	Qamari string `json:"qamari"`
	Jalali string `json:"jalali"`
}

// CalendarMonth is one month of the upstream year document.
type CalendarMonth struct {
	Header CalendarHeader  `json:"header"`
	Events []CalendarEvent `json:"events"`
}

// Holiday is one official public holiday, on a single date.
type Holiday struct {
	Date      string   `json:"date"`             // Gregorian, YYYY-MM-DD
	JalaliDMY string   `json:"jalali,omitempty"` // Jalali, YYYY/MM/DD
	Occasions []string `json:"occasions"`        // one date can carry several
	Weekday   string   `json:"weekday"`
}

// CalendarDay is one cell of a rendered month grid.
type CalendarDay struct {
	Date      string   `json:"date"`
	JalaliDay int      `json:"jalali_day"`
	Weekday   string   `json:"weekday"`
	Holiday   bool     `json:"holiday"`
	Occasions []string `json:"occasions,omitempty"`
	Today     bool     `json:"today,omitempty"`
}

// CalendarMonthView is a Jalali month ready to render, with the leading blanks for a grid.
type CalendarMonthView struct {
	JalaliYear    int           `json:"jalali_year"`
	JalaliMonth   int           `json:"jalali_month"`
	MonthName     string        `json:"month_name"`
	MonthNameEn   string        `json:"month_name_en"`
	GregorianSpan string        `json:"gregorian_span"`
	StartsOn      string        `json:"starts_on"`
	EndsOn        string        `json:"ends_on"`
	LeadingBlanks int           `json:"leading_blanks"`
	Days          []CalendarDay `json:"days"`
	Holidays      int           `json:"holidays"`
}

// ServiceDay says which timetable runs on a date, and why.
type ServiceDay struct {
	Date      string   `json:"date"`
	Jalali    string   `json:"jalali,omitempty"`
	Weekday   string   `json:"weekday"`
	Service   string   `json:"service"` // "weekday" or "holiday"
	Holiday   bool     `json:"holiday"`
	Occasions []string `json:"occasions,omitempty"`
	// Closed is true when no line runs at all on this day. ClosedLines lists
	// the lines that publish no timetable for it — Line 2 does not run on
	// public holidays while Line 1 keeps a reduced timetable.
	Closed      bool     `json:"closed"`
	ClosedLines []string `json:"closed_lines,omitempty"`
	Source      string   `json:"source"` // "calendar", "assumed" when the cache is cold
}

// UpcomingHoliday is the next public holiday, with how far off it is.
type UpcomingHoliday struct {
	Holiday
	DaysAway int `json:"days_away"`
}

// TodayStatus is the service day plus the current time, service window and next holiday.
type TodayStatus struct {
	ServiceDay
	WeekdayFa   string `json:"weekday_fa,omitempty"`
	MonthName   string `json:"jalali_month_name,omitempty"`
	MonthNameEn string `json:"jalali_month_name_en,omitempty"`
	Now         string `json:"now"`
	Timezone    string `json:"timezone"`

	FirstTrain        string `json:"first_train,omitempty"`
	LastTrain         string `json:"last_train,omitempty"`
	OpenNow           bool   `json:"open_now"`
	Status            string `json:"status"`
	MinutesUntilOpen  *int   `json:"minutes_until_open,omitempty"`
	MinutesUntilClose *int   `json:"minutes_until_close,omitempty"`

	NextHoliday *UpcomingHoliday `json:"next_holiday,omitempty"`
}

// CalendarStatus is the cache metadata, mirroring /stations/osm/status.
type CalendarStatus struct {
	Configured   bool   `json:"configured"`
	Loaded       bool   `json:"loaded"`
	Years        []int  `json:"years"`
	Holidays     int    `json:"holidays"`
	FetchedAt    string `json:"fetched_at,omitempty"`
	AgeSeconds   int64  `json:"age_seconds,omitempty"`
	RefreshAfter string `json:"refresh_after,omitempty"`
	Source       string `json:"source,omitempty"`
	LastError    string `json:"last_error,omitempty"`
}
