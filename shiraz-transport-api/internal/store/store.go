// Package store turns the raw configs.* datasets into the indexed, immutable
// structures the handlers and services actually query: an ID -> station map, a
// per-line ordered list, a precomputed weighted graph, and the interchange
// pairs. Everything is built exactly once at startup, so request handling is
// O(1) lookups instead of the repeated full-slice scans it used to do.
package store

import (
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"
)

// TransferMinutes is the time cost charged for changing lines at an interchange
// (walk between platforms + expected wait for the next train).
const TransferMinutes = 5

// Edge kinds.
const (
	EdgeRide     = "ride"
	EdgeTransfer = "transfer"
)

// StatusOperational is the line/station status that admits a station to the
// routing graph, nearby search and the GTFS feed.
const StatusOperational = "operational"

// Shiraz bounding box; a located metro station must fall inside it.
const (
	shirazMinLat, shirazMaxLat = 29.40, 29.90
	shirazMinLon, shirazMaxLon = 52.30, 52.75
)

// Edge is one weighted move in the station graph.
type Edge struct {
	To      string `json:"to"`
	Kind    string `json:"kind"`
	Minutes int    `json:"minutes"`
}

var (
	byID         map[string]models.RichStation
	allList      []models.RichStation
	openList     []models.RichStation // operational stations only
	lineStatus   map[string]string
	byLine       map[string][]models.RichStation
	indexOnLine  map[string]int // station ID -> 0-based position within its line
	graph        map[string][]Edge
	interchanges []models.RichStation
	partnerOf    map[string][]string
	lineByID     map[string]models.MetroLineInfo
	fareByID     map[string]models.Fare
	// stationByName resolves a Persian or English station name (lower-cased,
	// trimmed) to its ID. Used to join the name-keyed schedule data.
	stationByName map[string]string
)

// Build indexes the loaded configs and validates the dataset invariants.
// It must be called after configs.LoadAll and before any route is served.
func Build() error {
	lineLists := configs.StationLists()

	lineStatus = make(map[string]string, len(configs.MetroLines.Lines))
	for _, l := range configs.MetroLines.Lines {
		lineStatus[l.ID] = l.Status
	}

	total := 0
	for _, l := range lineLists {
		total += len(l)
	}
	if total == 0 {
		return fmt.Errorf("no stations loaded")
	}

	byID = make(map[string]models.RichStation, total)
	// A fresh backing array: never append to the per-line config slices, which
	// would otherwise scribble into the global dataset via a shared array.
	allList = make([]models.RichStation, 0, total)
	openList = make([]models.RichStation, 0, total)
	byLine = make(map[string][]models.RichStation, len(lineLists))
	indexOnLine = make(map[string]int, total)
	stationByName = make(map[string]string, total*2)
	interchanges = nil

	// Deterministic line order so /stations/all is stable across restarts.
	lineIDs := make([]string, 0, len(lineLists))
	for id := range lineLists {
		lineIDs = append(lineIDs, id)
	}
	sort.Strings(lineIDs)

	for _, lineID := range lineIDs {
		list := append([]models.RichStation(nil), lineLists[lineID]...)
		sort.SliceStable(list, func(i, j int) bool { return list[i].Order < list[j].Order })

		status, known := lineStatus[lineID]
		if len(list) > 0 && !known {
			return fmt.Errorf("%s has stations but no record in lines.json", lineID)
		}

		for i, s := range list {
			if s.Status == "" {
				s.Status = status
			}
			if s.ID == "" {
				return fmt.Errorf("%s: station at order %d has an empty id", lineID, s.Order)
			}
			if prev, dup := byID[s.ID]; dup {
				return fmt.Errorf("duplicate station id %q (lines %s and %s)", s.ID, prev.LineID, s.LineID)
			}
			if s.LineID != lineID {
				return fmt.Errorf("station %s declares line_id %q but lives in %s", s.ID, s.LineID, lineID)
			}
			if s.Order != i+1 {
				return fmt.Errorf("%s: station %s has order %d, expected %d (orders must be contiguous from 1)", lineID, s.ID, s.Order, i+1)
			}

			if err := validateLocation(s); err != nil {
				return err
			}

			byID[s.ID] = s
			list[i] = s
			indexOnLine[s.ID] = i
			allList = append(allList, s)
			if s.Status == StatusOperational {
				openList = append(openList, s)
				if s.Interchange {
					interchanges = append(interchanges, s)
				}
			}
			registerName(s.Name, s.ID)
			registerName(s.NameEn, s.ID)
		}
		byLine[lineID] = list
	}

	if err := buildInterchangeGraph(); err != nil {
		return err
	}

	// Derived before lineByID is populated, so the index and the raw dataset
	// hand out the same enriched line records.
	buildLineConnections()

	lineByID = make(map[string]models.MetroLineInfo, len(configs.MetroLines.Lines))
	for _, l := range configs.MetroLines.Lines {
		lineByID[l.ID] = l
	}

	fareByID = make(map[string]models.Fare, len(configs.MetroFares.Fares))
	for _, f := range configs.MetroFares.Fares {
		fareByID[f.ID] = f
	}

	if err := buildBusIndex(); err != nil {
		return err
	}

	// Publish the new generation last, so nothing caches a value derived from a
	// half-built store.
	generation.Add(1)

	return nil
}

// generation counts completed Builds. Everything the store exposes is immutable
// between them, which is what lets callers cache values derived from it; they
// hold on to the generation they computed against and recompute when it moves.
var generation atomic.Uint64

// Generation returns the current dataset generation. It changes only when
// Build() completes.
func Generation() uint64 { return generation.Load() }

func registerName(name, id string) {
	key := normalizeName(name)
	if key == "" {
		return
	}
	if _, exists := stationByName[key]; !exists {
		stationByName[key] = id
	}
}

func normalizeName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// buildInterchangeGraph resolves every interchange to its partner(s) and then
// materialises the full weighted adjacency list.
// Located reports whether a station carries coordinates. A station on a line
// under construction may legitimately have none yet.
func Located(s models.RichStation) bool { return s.Lat != 0 || s.Lon != 0 }

func validateLocation(s models.RichStation) error {
	if !Located(s) {
		if s.Status == StatusOperational {
			return fmt.Errorf("station %s is operational but has no coordinates", s.ID)
		}
		return nil
	}
	if s.Lat == 0 || s.Lon == 0 {
		return fmt.Errorf("station %s has only one coordinate", s.ID)
	}
	if s.Lat < shirazMinLat || s.Lat > shirazMaxLat || s.Lon < shirazMinLon || s.Lon > shirazMaxLon {
		return fmt.Errorf("station %s is outside Shiraz (%.4f, %.4f)", s.ID, s.Lat, s.Lon)
	}
	return nil
}

func buildInterchangeGraph() error {
	partnerOf = make(map[string][]string, len(interchanges)*2)

	for _, s := range allList {
		if !s.Interchange {
			continue
		}
		if len(s.InterchangeWith) == 0 {
			return fmt.Errorf("station %s is flagged as an interchange but interchange_with is empty", s.ID)
		}
		for _, ref := range s.InterchangeWith {
			partner, err := resolvePartner(s, ref)
			if err != nil {
				return err
			}
			addPartner(s.ID, partner)
			// The dataset invariant is that interchanges declare each other, so
			// record the reverse edge too — a one-sided declaration still yields
			// a traversable graph instead of a silently unroutable network.
			addPartner(partner, s.ID)
		}
	}

	// Only operational stations get edges: a rider cannot board a line that
	// is still being built, so it must not appear in any route.
	graph = make(map[string][]Edge, len(openList))
	for _, s := range openList {
		line := byLine[s.LineID]
		idx := indexOnLine[s.ID]

		var edges []Edge
		if idx > 0 {
			prev := line[idx-1]
			edges = append(edges, Edge{To: prev.ID, Kind: EdgeRide, Minutes: TravelMinutes(s.LineID, idx, idx-1)})
		}
		if idx < len(line)-1 {
			next := line[idx+1]
			edges = append(edges, Edge{To: next.ID, Kind: EdgeRide, Minutes: TravelMinutes(s.LineID, idx, idx+1)})
		}
		for _, p := range partnerOf[s.ID] {
			if byID[p].Status != StatusOperational {
				continue
			}
			edges = append(edges, Edge{To: p, Kind: EdgeTransfer, Minutes: TransferMinutes})
		}
		graph[s.ID] = edges
	}

	return nil
}

// buildLineConnections fills MetroLineInfo.Connections from the interchange
// graph, so a line advertises where it meets its neighbours without lines.json
// restating what the station dataset already declares. It overwrites rather
// than appends: Build may run more than once in a process.
func buildLineConnections() {
	lineNames := make(map[string]models.MetroLineInfo, len(configs.MetroLines.Lines))
	for _, l := range configs.MetroLines.Lines {
		lineNames[l.ID] = l
	}

	// An open line advertises only open connections; a line under construction
	// may advertise where it will meet an open one.
	byLineID := make(map[string][]models.LineConnection, len(configs.MetroLines.Lines))
	for _, s := range allList {
		if !s.Interchange {
			continue
		}
		for _, partnerID := range partnerOf[s.ID] {
			partner, ok := byID[partnerID]
			if !ok || partner.LineID == s.LineID || partner.Status != StatusOperational {
				continue
			}
			other := lineNames[partner.LineID]
			byLineID[s.LineID] = append(byLineID[s.LineID], models.LineConnection{
				LineID:          partner.LineID,
				LineName:        other.Name,
				LineNameEn:      other.NameEn,
				StationID:       s.ID,
				StationName:     s.Name,
				StationNameEn:   s.NameEn,
				ToStationID:     partner.ID,
				ToStationName:   partner.Name,
				ToStationNameEn: partner.NameEn,
				TransferMinutes: TransferMinutes,
			})
		}
	}

	for i := range configs.MetroLines.Lines {
		conns := byLineID[configs.MetroLines.Lines[i].ID]
		if conns == nil {
			conns = []models.LineConnection{}
		}
		sort.SliceStable(conns, func(a, b int) bool {
			if conns[a].StationID != conns[b].StationID {
				return conns[a].StationID < conns[b].StationID
			}
			return conns[a].ToStationID < conns[b].ToStationID
		})
		configs.MetroLines.Lines[i].Connections = conns
	}
}

// resolvePartner accepts either an explicit station ID ("L2-09") or a line ID
// ("line2") in interchange_with. For a line ID it picks the geographically
// closest interchange on that line that points back — correct even once a line
// has more than one interchange with the same neighbour.
func resolvePartner(s models.RichStation, ref string) (string, error) {
	if other, ok := byID[ref]; ok {
		if other.ID == s.ID {
			return "", fmt.Errorf("station %s lists itself in interchange_with", s.ID)
		}
		return other.ID, nil
	}

	candidates, ok := byLine[ref]
	if !ok {
		return "", fmt.Errorf("station %s: interchange_with %q is neither a known station id nor a known line id", s.ID, ref)
	}

	best := ""
	bestDist := 0.0
	for _, other := range candidates {
		if !other.Interchange || other.ID == s.ID {
			continue
		}
		if !declares(other, s) {
			continue
		}
		d := utils.HaversineMeters(s.Lat, s.Lon, other.Lat, other.Lon)
		if best == "" || d < bestDist {
			best, bestDist = other.ID, d
		}
	}
	if best == "" {
		return "", fmt.Errorf("station %s declares an interchange with %s but no station there points back", s.ID, ref)
	}
	return best, nil
}

// declares reports whether other's interchange_with refers to s, by station ID
// or by s's line.
func declares(other, s models.RichStation) bool {
	for _, ref := range other.InterchangeWith {
		if ref == s.ID || ref == s.LineID {
			return true
		}
	}
	return false
}

func addPartner(from, to string) {
	for _, existing := range partnerOf[from] {
		if existing == to {
			return
		}
	}
	partnerOf[from] = append(partnerOf[from], to)
}

// ---- Segment timings -------------------------------------------------------

// line1ForwardSegment is the cost in minutes of the hop that *arrives* at
// 0-based index i travelling in the increasing-order direction. Line 1 hops are
// not uniform; these are the measured values carried over from v1.
func line1ForwardSegment(i int) int {
	switch {
	case i == 16 || i == 18:
		return 4
	case i == 17:
		return 3
	case i == 19:
		return 1
	default:
		return 2
	}
}

// line1BackwardSegment is the cost of the hop that arrives at index i
// travelling in the decreasing-order direction: the same physical segment as
// the forward hop arriving at i+1.
func line1BackwardSegment(i int) int {
	return line1ForwardSegment(i + 1)
}

// line2ForwardSegment is the cost of the hop that arrives at 0-based index i
// travelling Ghahremanan → Imam Hossein. The published Line 2 timetable gives
// Ghahremanan 06:00, Shohadaye Adel Abad 06:03, Basij 06:08 and, in the other
// direction, Imam Hossein 06:20, Basij 06:24, Adel Abad 06:29 — so the ends are
// measured and only the split of the five minutes across Dowlat and Rahmat is
// interpolated.
func line2ForwardSegment(i int) int {
	switch i {
	case 1:
		return 3 // Ghahremanan → Shohadaye Adel Abad
	case 4:
		return 1 // Rahmat → Basij
	case 5:
		return 4 // Basij → Imam Hossein
	default:
		return 2
	}
}

func line2BackwardSegment(i int) int {
	return line2ForwardSegment(i + 1)
}

const defaultSegmentMinutes = 2

// TravelMinutes returns the in-vehicle time between two 0-based station indices
// on a line. It is the single source of truth for ride durations — the
// timetable calculator and the trip planner both use it.
func TravelMinutes(lineID string, startIdx, destIdx int) int {
	total := 0
	if startIdx < destIdx {
		for i := startIdx + 1; i <= destIdx; i++ {
			total += segmentForward(lineID, i)
		}
		return total
	}
	for i := startIdx - 1; i >= destIdx; i-- {
		total += segmentBackward(lineID, i)
	}
	return total
}

func segmentForward(lineID string, i int) int {
	switch lineID {
	case "line1":
		return line1ForwardSegment(i)
	case "line2":
		return line2ForwardSegment(i)
	}
	return defaultSegmentMinutes
}

func segmentBackward(lineID string, i int) int {
	switch lineID {
	case "line1":
		return line1BackwardSegment(i)
	case "line2":
		return line2BackwardSegment(i)
	}
	return defaultSegmentMinutes
}

// ---- Accessors -------------------------------------------------------------

// StationByID is an O(1) replacement for the old full-slice scan.
func StationByID(id string) (models.RichStation, bool) {
	s, ok := byID[id]
	return s, ok
}

// StationByName resolves a Persian or English station name to a station.
func StationByName(name string) (models.RichStation, bool) {
	id, ok := stationByName[normalizeName(name)]
	if !ok {
		return models.RichStation{}, false
	}
	return byID[id], true
}

// AllStations returns every station, ordered by line then by station order.
// The slice is shared and must be treated as read-only.
func AllStations() []models.RichStation { return allList }

// OperationalStations returns only the stations a rider can use today.
// The slice is shared and must be treated as read-only.
func OperationalStations() []models.RichStation { return openList }

// LineStatus returns a line's status from lines.json ("" for an unknown line).
func LineStatus(lineID string) string { return lineStatus[lineID] }

// IsOperational reports whether a line carries passengers today.
func IsOperational(lineID string) bool { return lineStatus[lineID] == StatusOperational }

// StationsOnLine returns the stations of a line ordered by station order.
// The slice is shared and must be treated as read-only.
func StationsOnLine(lineID string) []models.RichStation { return byLine[lineID] }

// LineIDs returns the known line IDs in a stable order.
func LineIDs() []string {
	ids := make([]string, 0, len(byLine))
	for id := range byLine {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// LineByID returns the metadata for a line.
func LineByID(id string) (models.MetroLineInfo, bool) {
	l, ok := lineByID[id]
	return l, ok
}

// FareByID returns a single fare product.
func FareByID(id string) (models.Fare, bool) {
	f, ok := fareByID[id]
	return f, ok
}

// Neighbors returns the outgoing edges of a station.
func Neighbors(id string) []Edge { return graph[id] }

// IndexOnLine returns the 0-based position of a station within its own line.
func IndexOnLine(id string) (int, bool) {
	i, ok := indexOnLine[id]
	return i, ok
}

// Interchanges returns every operational station flagged as an interchange.
func Interchanges() []models.RichStation { return interchanges }

// PartnersOf returns the station IDs reachable from id by walking across an
// interchange.
func PartnersOf(id string) []string { return partnerOf[id] }
