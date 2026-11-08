package services

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

// GTFS is the interchange format every transit consumer already speaks:
// OpenTripPlanner, Transitland, Navitia, and the trip planners inside mapping
// apps. The datasets here are already GTFS-shaped — ordered stops per line,
// per-station first/last train, a fixed headway — so publishing a feed costs one
// generator and makes the network usable by software that will never call this
// API directly.
//
// Only operational lines are exported. A feed is a statement that service runs;
// including an unbuilt line would route riders onto trains that do not exist.
// A line that runs on some service days only (Line 2 closes on public holidays)
// simply gets no trips under the service it lacks, and calendar_dates.txt
// already moves holidays off the weekday service.

const (
	// GTFS route_type 1 is "Subway, Metro".
	gtfsRouteTypeSubway = "1"
	gtfsServiceWeekday  = "weekday"
	gtfsServiceHoliday  = "holiday"
)

// gtfsAgencyID identifies the operator across the feed's tables.
func gtfsAgencyID() string { return configs.City.ID + "metro" }

// gtfsCache holds the one current archive. Zipping a few thousand rows on every
// request would make this the most expensive endpoint in the API by a wide margin.
// The feed depends on the datasets, the holiday calendar and today's date (its
// validity window starts today), so all three form the key. Only the latest is
// kept: a stale feed is never asked for again.
var gtfsCache struct {
	mu   sync.Mutex
	key  string
	feed []byte
}

// GTFSFeed returns the whole feed as a zip archive. The slice is shared and
// must be treated as read-only.
func GTFSFeed() []byte {
	key := fmt.Sprintf("%d/%d/%s", store.Generation(), CalendarGeneration(), dayKey(cityNow()))

	gtfsCache.mu.Lock()
	defer gtfsCache.mu.Unlock()
	if gtfsCache.key != key || gtfsCache.feed == nil {
		gtfsCache.key, gtfsCache.feed = key, buildGTFSFeed()
	}
	return gtfsCache.feed
}

func buildGTFSFeed() []byte {
	lines := operationalLines()

	stops := map[string]models.RichStation{}
	for _, l := range lines {
		// A feed asserts that trains stop there: only the open stations.
		for _, s := range store.OpenStationsOnLine(l.ID) {
			stops[s.ID] = s
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	write := func(name string, rows [][]string) {
		if len(rows) <= 1 {
			return // header only: omit the file rather than ship an empty table
		}
		// A fixed modification time keeps the archive byte-identical across
		// restarts on the same day, so the ETag a client cached stays valid.
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.Modified = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return
		}
		cw := csv.NewWriter(w)
		_ = cw.WriteAll(rows)
		cw.Flush()
	}

	write("agency.txt", gtfsAgency())
	write("stops.txt", gtfsStops(stops))
	write("routes.txt", gtfsRoutes(lines))
	write("calendar.txt", gtfsCalendar())
	write("calendar_dates.txt", gtfsCalendarDates())
	trips, stopTimes, shapes := gtfsTrips(lines)
	write("trips.txt", trips)
	write("stop_times.txt", stopTimes)
	write("shapes.txt", shapes)
	write("transfers.txt", gtfsTransfers(stops))
	write("fare_attributes.txt", gtfsFareAttributes(lines))
	write("fare_rules.txt", gtfsFareRules(lines))
	write("translations.txt", gtfsTranslations(lines, stops))
	write("feed_info.txt", gtfsFeedInfo())

	if err := zw.Close(); err != nil {
		return nil
	}
	return buf.Bytes()
}

func operationalLines() []models.MetroLineInfo {
	var out []models.MetroLineInfo
	for _, l := range configs.MetroLines.Lines {
		if l.Status == store.StatusOperational {
			out = append(out, l)
		}
	}
	return out
}

func gtfsAgency() [][]string {
	n := configs.MetroNetworkInfo.Network
	return [][]string{
		{"agency_id", "agency_name", "agency_url", "agency_timezone", "agency_lang", "agency_phone"},
		{gtfsAgencyID(), n.OperatorEn, n.Website, configs.City.Timezone, configs.City.Language, n.Phone},
	}
}

func gtfsStops(stops map[string]models.RichStation) [][]string {
	rows := [][]string{{"stop_id", "stop_name", "stop_lat", "stop_lon", "location_type", "wheelchair_boarding"}}
	for _, s := range sortedStops(stops) {
		rows = append(rows, []string{
			s.ID,
			s.Name, // in agency_lang; the English name ships in translations.txt
			strconv.FormatFloat(s.Lat, 'f', 6, 64),
			strconv.FormatFloat(s.Lon, 'f', 6, 64),
			"0",
			gtfsWheelchair(s.Wheelchair),
		})
	}
	return rows
}

// gtfsWheelchair maps the dataset's values onto GTFS wheelchair_boarding:
// 1 = accessible, 2 = not accessible, 0 = no information. "planned" is a lift
// that does not exist yet, which for a rider today means not accessible.
func gtfsWheelchair(v string) string {
	switch v {
	case "yes":
		return "1"
	case "no", "planned":
		return "2"
	default:
		return "0"
	}
}

func gtfsRoutes(lines []models.MetroLineInfo) [][]string {
	rows := [][]string{{"route_id", "agency_id", "route_short_name", "route_long_name", "route_type", "route_color", "route_text_color"}}
	for _, l := range lines {
		rows = append(rows, []string{
			l.ID,
			gtfsAgencyID(),
			strconv.Itoa(l.Number),
			l.NameEn,
			gtfsRouteTypeSubway,
			strings.TrimPrefix(l.Color, "#"), // GTFS colours carry no leading #
			"FFFFFF",
		})
	}
	return rows
}

func gtfsCalendar() [][]string {
	start := cityNow()
	end := start.AddDate(1, 0, 0)
	const d = "20060102"
	return [][]string{
		{"service_id", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "start_date", "end_date"},
		{gtfsServiceWeekday, "1", "1", "1", "1", "1", "1", "1", start.Format(d), end.Format(d)},
		{gtfsServiceHoliday, "0", "0", "0", "0", "0", "0", "0", start.Format(d), end.Format(d)},
	}
}

func gtfsCalendarDates() [][]string {
	rows := [][]string{{"service_id", "date", "exception_type"}}
	const d = "20060102"
	today := cityNow()

	for _, h := range Holidays(0) {
		t, err := time.ParseInLocation("2006-01-02", h.Date, configs.City.Location())
		if err != nil || t.Before(today.AddDate(0, 0, -1)) {
			continue // a past exception is noise in a feed that starts today
		}
		stamp := t.Format(d)
		rows = append(rows,
			[]string{gtfsServiceWeekday, stamp, "2"},
			[]string{gtfsServiceHoliday, stamp, "1"},
		)
	}
	return rows
}

// gtfsTrips expands each line into one trip per departure per direction per
// service pattern, with the stop times and the shape that go with them.
// A GTFS trip is a train, so departures are generated from the terminus the
// train starts at and every later stop is that departure plus the cumulative
// segment time from store.TravelMinutes — the same costs the trip planner
// charges, so the feed and /trip can never disagree about a ride.
func gtfsTrips(lines []models.MetroLineInfo) (trips, stopTimes, shapes [][]string) {
	trips = [][]string{{"route_id", "service_id", "trip_id", "trip_headsign", "direction_id", "shape_id", "wheelchair_accessible"}}
	stopTimes = [][]string{{"trip_id", "arrival_time", "departure_time", "stop_id", "stop_sequence"}}
	shapes = [][]string{{"shape_id", "shape_pt_lat", "shape_pt_lon", "shape_pt_sequence"}}

	for _, l := range lines {
		// The stops the train makes. A station it passes through unopened is
		// left out, and the next stop's offset still counts the time through it.
		stations := store.OpenStationsOnLine(l.ID)
		if len(stations) < 2 {
			continue
		}

		for _, dir := range []struct {
			forward bool
			id      string
		}{{true, "0"}, {false, "1"}} {
			// Forward runs in the stored order; backward is the same stations
			// reversed, which is also the shape and the stop sequence.
			seq := make([]models.RichStation, len(stations))
			copy(seq, stations)
			if !dir.forward {
				for i, j := 0, len(seq)-1; i < j; i, j = i+1, j-1 {
					seq[i], seq[j] = seq[j], seq[i]
				}
			}

			shapeID := l.ID + "_" + dir.id
			for i, s := range seq {
				shapes = append(shapes, []string{
					shapeID,
					strconv.FormatFloat(s.Lat, 'f', 6, 64),
					strconv.FormatFloat(s.Lon, 'f', 6, 64),
					strconv.Itoa(i + 1),
				})
			}

			// GTFS wheelchair_accessible is a property of the trip, so it can
			// only claim 1 when every stop the train serves is step-free.
			lineWheelchair := "1"
			for _, s := range seq {
				if s.Wheelchair != "yes" {
					lineWheelchair = "0"
					break
				}
			}

			// Offsets from the origin terminus, in minutes.
			startIdx, _ := store.IndexOnLine(seq[0].ID)
			offsets := make([]int, len(seq))
			for i, s := range seq {
				idx, _ := store.IndexOnLine(s.ID)
				offsets[i] = store.TravelMinutes(l.ID, startIdx, idx)
			}

			for _, svc := range []struct {
				id      string
				holiday bool
			}{{gtfsServiceWeekday, false}, {gtfsServiceHoliday, true}} {
				table, headway, err := lineTimetable(l.ID, dir.forward, svc.holiday)
				if err != nil {
					continue // no published timetable for this line on this service
				}
				tr, ok := table[seq[0].Name]
				if !ok {
					continue
				}
				departures, err := generateTimes(tr.Start, tr.End, headway)
				if err != nil {
					continue
				}

				for n, dep := range departures {
					depTime, err := time.Parse(clockLayout, dep)
					if err != nil {
						continue
					}
					tripID := fmt.Sprintf("%s_%s_%s_%03d", l.ID, svc.id, dir.id, n+1)

					trips = append(trips, []string{
						l.ID, svc.id, tripID, seq[len(seq)-1].Name, dir.id, shapeID,
						lineWheelchair,
					})

					for i, s := range seq {
						t := gtfsClock(depTime.Hour()*60 + depTime.Minute() + offsets[i])
						stopTimes = append(stopTimes, []string{tripID, t, t, s.ID, strconv.Itoa(i + 1)})
					}
				}
			}
		}
	}
	return trips, stopTimes, shapes
}

// gtfsClock formats minutes after midnight as a GTFS time. GTFS counts past 24:00
// for a trip that runs over midnight, because the service day has not changed;
// wrapping to 00:10 would put the stop before the trip began.
func gtfsClock(minutes int) string {
	return fmt.Sprintf("%02d:%02d:00", minutes/60, minutes%60)
}

// gtfsTransfers publishes the interchange edges, but only where both ends are
// in the feed — an edge to a station on an unbuilt line would dangle.
func gtfsTransfers(stops map[string]models.RichStation) [][]string {
	rows := [][]string{{"from_stop_id", "to_stop_id", "transfer_type", "min_transfer_time"}}
	secs := strconv.Itoa(store.TransferMinutes() * 60)
	for _, s := range sortedStops(stops) {
		for _, p := range store.PartnersOf(s.ID) {
			if _, ok := stops[p]; !ok {
				continue
			}
			rows = append(rows, []string{s.ID, p, "2", secs})
		}
	}
	return rows
}

// gtfsFareAttributes exports the single-journey products, which is what a fare
// engine can actually apply. Multi-trip cards and concession fares depend on the
// rider, not the journey, so they have no place in fare_rules.
func gtfsFareAttributes(lines []models.MetroLineInfo) [][]string {
	rows := [][]string{{"fare_id", "price", "currency_type", "payment_method", "transfers"}}
	for _, f := range singleJourneyFares(lines) {
		transfers := "0"
		if f.TransferAllowed {
			transfers = "" // empty means unlimited transfers in GTFS
		}
		rows = append(rows, []string{
			f.ID,
			strconv.Itoa(f.Price),
			configs.MetroFares.Currency,
			"1", // paid before boarding
			transfers,
		})
	}
	return rows
}

func gtfsFareRules(lines []models.MetroLineInfo) [][]string {
	rows := [][]string{{"fare_id", "route_id"}}
	for _, f := range singleJourneyFares(lines) {
		for _, l := range lines {
			if coversAll(f.ValidForLines, []string{l.ID}) {
				rows = append(rows, []string{f.ID, l.ID})
			}
		}
	}
	return rows
}

func singleJourneyFares(lines []models.MetroLineInfo) []models.Fare {
	var out []models.Fare
	for _, f := range configs.MetroFares.Fares {
		if !isSingleJourneyFare(f) {
			continue
		}
		for _, l := range lines {
			if coversAll(f.ValidForLines, []string{l.ID}) {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

// gtfsTranslations carries the second language. The feed's own language is the
// city's, matching the signage a rider sees, and GTFS-Translations is the spec's
// way to ship another without a second feed.
func gtfsTranslations(lines []models.MetroLineInfo, stops map[string]models.RichStation) [][]string {
	rows := [][]string{{"table_name", "field_name", "language", "translation", "record_id"}}
	for _, s := range sortedStops(stops) {
		if s.NameEn == "" {
			continue
		}
		rows = append(rows, []string{"stops", "stop_name", "en", s.NameEn, s.ID})
	}
	for _, l := range lines {
		rows = append(rows, []string{"routes", "route_long_name", configs.City.Language, l.Name, l.ID})
	}
	return rows
}

func gtfsFeedInfo() [][]string {
	n := configs.MetroNetworkInfo.Network
	start := cityNow()
	const d = "20060102"
	return [][]string{
		{"feed_publisher_name", "feed_publisher_url", "feed_lang", "default_lang", "feed_start_date", "feed_end_date", "feed_version"},
		{n.OperatorEn, n.Website, configs.City.Language, "en", start.Format(d), start.AddDate(1, 0, 0).Format(d),
			start.Format("2006-01-02") + "-g" + strconv.FormatUint(store.Generation(), 10)},
	}
}

func sortedStops(stops map[string]models.RichStation) []models.RichStation {
	out := make([]models.RichStation, 0, len(stops))
	for _, s := range stops {
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
