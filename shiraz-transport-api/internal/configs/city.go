package configs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"time"

	// The tz database in the binary, so a city's timezone resolves on any host and
	// a container without zoneinfo cannot silently run on the wrong clock.
	_ "time/tzdata"

	"shiraztransport/internal/models"
)

// Calendar systems a city can declare.
const (
	// CalendarJalali enables the Jalali month views and the Iranian public-holiday
	// source (CALANDER_API), whose documents are keyed by Jalali year.
	CalendarJalali = "jalali"
	// CalendarGregorian has no holiday source yet: every day runs the weekday
	// timetable and the Jalali views answer 404.
	CalendarGregorian = "gregorian"
)

// CityConfig is a city pack's city.json: everything about a city that code would
// otherwise have to hard-code. It is settings rather than public data, which is
// what network.json is for.
type CityConfig struct {
	// ID is the pack's directory name and the value of the CITY variable.
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	// Timezone is an IANA name. Every "now" and every service date is taken here.
	Timezone string `json:"timezone"`
	// Language is the BCP 47 tag of the `name` fields, used for the GTFS feed and
	// when asking Nominatim for names.
	Language string `json:"language"`
	Calendar string `json:"calendar"`
	// Bounds is the sanity box for the datasets: a located station, stop or shape
	// outside it is a typo in the JSON. Make it generous enough for outlying stops.
	Bounds models.NetworkBoundingBox `json:"bounds"`
	// OSMBounds is the area queried from Overpass and Nominatim, where a wide
	// sanity box would pull in neighbouring towns. It defaults to Bounds.
	OSMBounds *models.NetworkBoundingBox `json:"osm_bounds,omitempty"`
	// TransferMinutes is the cost of changing lines at an interchange: the walk
	// between platforms plus the expected wait.
	TransferMinutes int `json:"transfer_minutes"`
	// DefaultSegmentMinutes prices a hop on a line that has no segment_minutes.
	DefaultSegmentMinutes int `json:"default_segment_minutes"`
	// RedisPrefix namespaces route history, so cities can share one Redis without
	// reading each other's tokens. It defaults to "hist:<id>:".
	RedisPrefix string `json:"redis_prefix,omitempty"`

	location *time.Location
}

// Location is the city's timezone. It is resolved once at load, so calling it per
// request costs nothing; time.LoadLocation would read the tz database every time.
func (c CityConfig) Location() *time.Location {
	if c.location == nil {
		return time.UTC
	}
	return c.location
}

// UsesJalali reports whether the Jalali views and holiday source apply.
func (c CityConfig) UsesJalali() bool { return c.Calendar == CalendarJalali }

// APITitle is the name the API goes by in its banner, Swagger UI and logs.
func (c CityConfig) APITitle() string { return c.NameEn + " Transport API" }

// OSMBox is the area to query from OpenStreetMap services.
func (c CityConfig) OSMBox() models.NetworkBoundingBox {
	if c.OSMBounds != nil {
		return *c.OSMBounds
	}
	return c.Bounds
}

// Contains reports whether a coordinate falls inside the sanity box.
func (c CityConfig) Contains(lat, lon float64) bool {
	b := c.Bounds
	return lat >= b.MinLat && lat <= b.MaxLat && lon >= b.MinLon && lon <= b.MaxLon
}

// OverpassBBox formats the query area as Overpass wants it: south,west,north,east.
func (c CityConfig) OverpassBBox() string {
	b := c.OSMBox()
	return coord(b.MinLat) + "," + coord(b.MinLon) + "," + coord(b.MaxLat) + "," + coord(b.MaxLon)
}

// NominatimViewbox formats the query area as Nominatim wants it: west,north,east,south.
func (c CityConfig) NominatimViewbox() string {
	b := c.OSMBox()
	return coord(b.MinLon) + "," + coord(b.MaxLat) + "," + coord(b.MaxLon) + "," + coord(b.MinLat)
}

func coord(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

var cityID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// loadCityConfig reads and checks city.json. Unknown fields are refused because a
// misspelt optional setting would otherwise silently take its default.
func loadCityConfig(fsys fs.FS) (CityConfig, error) {
	var c CityConfig
	f, err := fsys.Open("city.json")
	if err != nil {
		return c, fmt.Errorf("city.json: %w", err)
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("city.json: %w", err)
	}

	switch {
	case !cityID.MatchString(c.ID):
		return c, fmt.Errorf("city.json: id %q must be lower-case letters, digits and hyphens", c.ID)
	case c.Name == "" || c.NameEn == "":
		return c, fmt.Errorf("city.json: name and name_en are required")
	case c.Language == "":
		return c, fmt.Errorf("city.json: language is required")
	case c.Calendar != CalendarJalali && c.Calendar != CalendarGregorian:
		return c, fmt.Errorf("city.json: calendar %q must be %q or %q", c.Calendar, CalendarJalali, CalendarGregorian)
	case c.TransferMinutes <= 0:
		return c, fmt.Errorf("city.json: transfer_minutes must be positive")
	case c.DefaultSegmentMinutes <= 0:
		return c, fmt.Errorf("city.json: default_segment_minutes must be positive")
	}
	if err := validBox("bounds", c.Bounds); err != nil {
		return c, err
	}
	if c.OSMBounds != nil {
		if err := validBox("osm_bounds", *c.OSMBounds); err != nil {
			return c, err
		}
	}

	if c.location, err = time.LoadLocation(c.Timezone); err != nil || c.Timezone == "" {
		return c, fmt.Errorf("city.json: timezone %q is not an IANA zone name", c.Timezone)
	}
	if c.RedisPrefix == "" {
		c.RedisPrefix = "hist:" + c.ID + ":"
	}
	return c, nil
}

func validBox(field string, b models.NetworkBoundingBox) error {
	if b.MinLat >= b.MaxLat || b.MinLon >= b.MaxLon ||
		b.MinLat < -90 || b.MaxLat > 90 || b.MinLon < -180 || b.MaxLon > 180 {
		return fmt.Errorf("city.json: %s is not a valid box: %+v", field, b)
	}
	return nil
}
