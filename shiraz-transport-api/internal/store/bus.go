package store

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"
)

var busStopFixes = strings.NewReplacer(
	"بولوار", "بلوار",
	"بلاور", "بلوار",
	"چهار راه", "چهارراه",
	"چهاراه", "چهارراه",
	"چهاررااه", "چهارراه",
	"چهاررراه", "چهارراه",
	"(ع)", "",
	"(ص)", "",
	"ایسگاه", "ایستگاه",
	"حسینه", "حسینیه",
	"ولعصر", "ولیعصر",
)

func BusStopKey(name string) string {
	s := utils.FoldPersian(busStopFixes.Replace(name))
	s = strings.TrimSuffix(s, " ع")
	return strings.ReplaceAll(s, " ", "")
}

var (
	busStopList []models.BusStopInfo
	// busStopKeys holds busStopList[i]'s folded spellings, so a search compares
	// instead of folding every spelling of every stop per query.
	busStopKeys      [][]string
	busStopByID      map[string]models.BusStopInfo
	busStopIDByKey   map[string]string
	busRoutes        []models.BusRoute
	busRouteByID     map[string]models.BusRoute
	busStopsAtRoute  map[string][]string
	busStopsAtMetro  map[string][]string
	busRoutesAtMetro map[string][]string
	busShapes        map[string][]models.BusShape
)

// Shiraz and its served villages (قلات, گویم, کرونی) fit in this box; a stop
// or shape outside it is a typo in the JSON, not a real place.
const (
	busMinLat, busMaxLat = 29.3, 30.0
	busMinLon, busMaxLon = 52.2, 52.9
)

func inShiraz(lat, lon float64) bool {
	return lat >= busMinLat && lat <= busMaxLat && lon >= busMinLon && lon <= busMaxLon
}

func buildBusIndex() error {
	stops := configs.BusStops.Stops
	routes := configs.BusRoutes.Routes

	busStopByID = make(map[string]models.BusStopInfo, len(stops))
	busStopIDByKey = make(map[string]string, len(stops)*2)
	busStopsAtMetro = make(map[string][]string)
	busRoutesAtMetro = make(map[string][]string)
	busRouteByID = make(map[string]models.BusRoute, len(routes))
	busStopsAtRoute = make(map[string][]string, len(routes))

	routesAt := make(map[string][]string, len(stops))

	for i, s := range stops {
		if s.ID == "" {
			return fmt.Errorf("bus stop at position %d has an empty id", i+1)
		}
		if strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("bus stop %s has an empty name", s.ID)
		}
		if _, dup := busStopByID[s.ID]; dup {
			return fmt.Errorf("duplicate bus stop id %q", s.ID)
		}
		if (s.Lat == 0) != (s.Lon == 0) {
			return fmt.Errorf("bus stop %s (%s) has one coordinate but not the other", s.ID, s.Name)
		}
		if s.Located() && !inShiraz(s.Lat, s.Lon) {
			return fmt.Errorf("bus stop %s (%s) is at %.5f,%.5f, outside Shiraz", s.ID, s.Name, s.Lat, s.Lon)
		}
		switch s.CoordMatch {
		case "":
			if s.Located() {
				return fmt.Errorf("bus stop %s (%s) has coordinates but no coord_match", s.ID, s.Name)
			}
		case "name", "order":
			if !s.Located() {
				return fmt.Errorf("bus stop %s (%s) has coord_match %q but no coordinates", s.ID, s.Name, s.CoordMatch)
			}
		default:
			return fmt.Errorf("bus stop %s (%s) has unknown coord_match %q", s.ID, s.Name, s.CoordMatch)
		}
		if s.MetroStationID != "" {
			if _, ok := byID[s.MetroStationID]; !ok {
				return fmt.Errorf("bus stop %s (%s) is linked to unknown metro station %q", s.ID, s.Name, s.MetroStationID)
			}
			busStopsAtMetro[s.MetroStationID] = append(busStopsAtMetro[s.MetroStationID], s.ID)
		}
		for _, spelling := range append([]string{s.Name}, s.Aliases...) {
			key := BusStopKey(spelling)
			if key == "" {
				return fmt.Errorf("bus stop %s: spelling %q folds to nothing", s.ID, spelling)
			}
			if other, taken := busStopIDByKey[key]; taken && other != s.ID {
				return fmt.Errorf("bus stops %s and %s both answer to %q; merge them or spell them apart", other, s.ID, spelling)
			}
			busStopIDByKey[key] = s.ID
		}
		rec := s
		rec.Aliases = append([]string(nil), s.Aliases...)
		busStopByID[s.ID] = models.BusStopInfo{BusStopRecord: rec}
	}

	busRoutes = make([]models.BusRoute, 0, len(routes))
	for _, r := range routes {
		if r.ID == "" {
			return fmt.Errorf("bus route with code %q has an empty id", r.Code)
		}
		if _, dup := busRouteByID[r.ID]; dup {
			return fmt.Errorf("duplicate bus route id %q", r.ID)
		}
		if len(r.Stops) < 2 {
			return fmt.Errorf("bus route %s has %d stops, need at least 2", r.ID, len(r.Stops))
		}
		switch r.Source {
		case "operator", "osm":
		default:
			return fmt.Errorf("bus route %s has unknown source %q (want operator or osm)", r.ID, r.Source)
		}

		route := r
		route.Stops = make([]models.BusRouteStop, 0, len(r.Stops))
		ids := make([]string, 0, len(r.Stops))
		var metro []string
		metroSeen := map[string]bool{}
		for i, s := range r.Stops {
			if s.Order != i+1 {
				return fmt.Errorf("bus route %s: stop %d has order %d, expected %d", r.ID, i+1, s.Order, i+1)
			}
			rec, ok := busStopByID[s.StopID]
			if !ok {
				return fmt.Errorf("bus route %s: stop %d references unknown stop_id %q", r.ID, i+1, s.StopID)
			}
			if s.Name != rec.Name && !contains(rec.Aliases, s.Name) {
				return fmt.Errorf("bus route %s: stop %d is spelled %q, which stop %s does not answer to", r.ID, i+1, s.Name, s.StopID)
			}
			call := s
			call.MetroStationID = rec.MetroStationID
			call.Lat, call.Lon = rec.Lat, rec.Lon
			route.Stops = append(route.Stops, call)
			ids = append(ids, s.StopID)
			if n := len(routesAt[s.StopID]); n == 0 || routesAt[s.StopID][n-1] != r.ID {
				routesAt[s.StopID] = append(routesAt[s.StopID], r.ID)
			}
			if id := rec.MetroStationID; id != "" && !metroSeen[id] {
				metroSeen[id] = true
				metro = append(metro, id)
				busRoutesAtMetro[id] = append(busRoutesAtMetro[id], r.ID)
			}
		}
		route.From = route.Stops[0].Name
		route.To = route.Stops[len(route.Stops)-1].Name
		route.StopCount = len(route.Stops)
		route.MetroStations = metro
		if route.MetroStations == nil {
			route.MetroStations = []string{}
		}
		busRoutes = append(busRoutes, route)
		busRouteByID[r.ID] = route
		busStopsAtRoute[r.ID] = ids
	}

	busStopList = make([]models.BusStopInfo, 0, len(stops))
	busStopKeys = make([][]string, 0, len(stops))
	for _, s := range stops {
		keys := []string{BusStopKey(s.Name)}
		for _, alias := range s.Aliases {
			keys = append(keys, BusStopKey(alias))
		}
		busStopKeys = append(busStopKeys, keys)

		info := busStopByID[s.ID]
		info.Routes = routesAt[s.ID]
		if info.Routes == nil {
			info.Routes = []string{}
		}
		SortBusRouteIDs(info.Routes)
		busStopByID[s.ID] = info
		busStopList = append(busStopList, info)
	}
	for _, ids := range busRoutesAtMetro {
		SortBusRouteIDs(ids)
	}
	return buildBusShapes()
}

// buildBusShapes indexes the OpenStreetMap polylines by route and stamps each
// route's length from its forward shape. A shape naming an unknown route or a
// direction other than forward/backward is a dataset error.
func buildBusShapes() error {
	busShapes = make(map[string][]models.BusShape)
	seen := map[string]bool{}
	for i, sh := range configs.BusGeometry.Shapes {
		route, ok := busRouteByID[sh.RouteID]
		if !ok {
			return fmt.Errorf("bus shape %d references unknown route %q", i+1, sh.RouteID)
		}
		if sh.Direction != "forward" && sh.Direction != "backward" {
			return fmt.Errorf("bus shape %d (route %s) has direction %q, want forward or backward", i+1, sh.RouteID, sh.Direction)
		}
		k := sh.RouteID + ":" + sh.Direction
		if seen[k] {
			return fmt.Errorf("bus route %s has two %s shapes", sh.RouteID, sh.Direction)
		}
		seen[k] = true
		if len(sh.Parts) == 0 {
			return fmt.Errorf("bus shape %d (route %s %s) has no parts", i+1, sh.RouteID, sh.Direction)
		}
		shape := sh
		shape.Parts = make([][][2]float64, 0, len(sh.Parts))
		for p, part := range sh.Parts {
			if len(part) < 2 {
				return fmt.Errorf("bus shape %d (route %s %s) part %d has %d points, need at least 2", i+1, sh.RouteID, sh.Direction, p+1, len(part))
			}
			for _, c := range part {
				if !inShiraz(c[1], c[0]) {
					return fmt.Errorf("bus shape %d (route %s %s) leaves Shiraz at %.5f,%.5f", i+1, sh.RouteID, sh.Direction, c[1], c[0])
				}
			}
			shape.Parts = append(shape.Parts, append([][2]float64(nil), part...))
		}
		busShapes[sh.RouteID] = append(busShapes[sh.RouteID], shape)
		if sh.Direction == "forward" || route.LengthKm == 0 {
			route.LengthKm = sh.LengthKm
			busRouteByID[sh.RouteID] = route
		}
	}
	for i := range busRoutes {
		busRoutes[i].LengthKm = busRouteByID[busRoutes[i].ID].LengthKm
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func SortBusRouteIDs(ids []string) {
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := busRouteByID[ids[i]], busRouteByID[ids[j]]
		if na, nb := routeNumber(a.Code), routeNumber(b.Code); na != nb {
			return na < nb
		}
		return ids[i] < ids[j]
	})
}

// routeNumber is a route code's leading number, so "9" sorts before "16" and "27b"
// beside "27". A code with no leading number sorts after every one that has it.
func routeNumber(code string) int {
	n, digits := 0, false
	for _, r := range code {
		if r < '0' || r > '9' {
			break
		}
		n, digits = n*10+int(r-'0'), true
	}
	if !digits {
		return math.MaxInt
	}
	return n
}

func BusRoutes() []models.BusRoute { return busRoutes }

func BusRouteByID(id string) (models.BusRoute, bool) {
	r, ok := busRouteByID[id]
	return r, ok
}

func BusStops() []models.BusStopInfo { return busStopList }

// BusStopKeys returns the folded spellings of BusStops()[i]. Shared; treat as read-only.
func BusStopKeys(i int) []string { return busStopKeys[i] }

func BusStopByID(id string) (models.BusStopInfo, bool) {
	s, ok := busStopByID[id]
	return s, ok
}

func BusStopByName(name string) (models.BusStopInfo, bool) {
	id, ok := busStopIDByKey[BusStopKey(name)]
	if !ok {
		return models.BusStopInfo{}, false
	}
	return busStopByID[id], true
}

func BusRouteStopIDs(routeID string) []string { return busStopsAtRoute[routeID] }

// BusShapes returns the OpenStreetMap polylines of a route, forward first
// when both directions exist. Shared; treat as read-only.
func BusShapes(routeID string) []models.BusShape { return busShapes[routeID] }

func BusStopsAtMetro(stationID string) []string { return busStopsAtMetro[stationID] }

func BusRoutesAtMetro(stationID string) []string { return busRoutesAtMetro[stationID] }
