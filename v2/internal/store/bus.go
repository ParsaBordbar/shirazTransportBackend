package store

import (
	"fmt"
	"sort"
	"strings"

	"shirazMetro/internal/configs"
	"shirazMetro/internal/models"
	"shirazMetro/internal/utils"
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
	busStopList      []models.BusStopInfo
	busStopByID      map[string]models.BusStopInfo
	busStopIDByKey   map[string]string
	busRoutes        []models.BusRoute
	busRouteByID     map[string]models.BusRoute
	busStopsAtRoute  map[string][]string
	busStopsAtMetro  map[string][]string
	busRoutesAtMetro map[string][]string
)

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
	for _, s := range stops {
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

func routeNumber(code string) int {
	n := 0
	for _, r := range code {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func BusRoutes() []models.BusRoute { return busRoutes }

func BusRouteByID(id string) (models.BusRoute, bool) {
	r, ok := busRouteByID[id]
	return r, ok
}

func BusStops() []models.BusStopInfo { return busStopList }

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

func BusStopsAtMetro(stationID string) []string { return busStopsAtMetro[stationID] }

func BusRoutesAtMetro(stationID string) []string { return busRoutesAtMetro[stationID] }
