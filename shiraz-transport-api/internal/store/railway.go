package store

import (
	"fmt"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"
)

// RailwayStationKey folds a railway station spelling for lookup, on top of
// Persian character folding, and drops spaces so "راه‌آهن" and "راه آهن" are one
// key.
func RailwayStationKey(name string) string {
	return strings.ReplaceAll(utils.FoldPersian(name), " ", "")
}

var (
	railStationList    []models.RailwayStationInfo
	railStationKeys    [][]string
	railStationByID    map[string]models.RailwayStationInfo
	railStationIDByKey map[string]string
)

// buildRailwayIndex validates and indexes railStations.json. It runs after the
// bus and metro station indexes, because railway stations link to metro stations
// and inherit the routes of their linked bus stops.
func buildRailwayIndex() error {
	stations := configs.RailStations.Stations

	list := make([]models.RailwayStationInfo, 0, len(stations))
	railByID := make(map[string]models.RailwayStationInfo, len(stations))
	byKey := make(map[string]string, len(stations)*3)
	keysList := make([][]string, 0, len(stations))

	for i, s := range stations {
		if strings.TrimSpace(s.ID) == "" {
			return fmt.Errorf("railway station at position %d has an empty id", i+1)
		}
		if strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("railway station %s has an empty name", s.ID)
		}
		if _, dup := railByID[s.ID]; dup {
			return fmt.Errorf("duplicate railway station id %q", s.ID)
		}
		if (s.Lat == 0) != (s.Lon == 0) {
			return fmt.Errorf("railway station %s (%s) has one coordinate but not the other", s.ID, s.Name)
		}
		if !s.Located() {
			return fmt.Errorf("railway station %s (%s) has no coordinates", s.ID, s.Name)
		}
		if !configs.City.Contains(s.Lat, s.Lon) {
			return fmt.Errorf("railway station %s (%s) is at %.5f,%.5f, outside %s", s.ID, s.Name, s.Lat, s.Lon, configs.City.NameEn)
		}
		switch s.OSMType {
		case "":
			if s.OSMID != 0 {
				return fmt.Errorf("railway station %s (%s) has osm_id %d but no osm_type", s.ID, s.Name, s.OSMID)
			}
		case "node", "way", "relation":
			if s.OSMID <= 0 {
				return fmt.Errorf("railway station %s (%s) has osm_type %q but no positive osm_id", s.ID, s.Name, s.OSMType)
			}
		default:
			return fmt.Errorf("railway station %s (%s) has unknown osm_type %q (want node, way or relation)", s.ID, s.Name, s.OSMType)
		}
		if s.MetroStationID != "" {
			if _, ok := byID[s.MetroStationID]; !ok {
				return fmt.Errorf("railway station %s (%s) is linked to unknown metro station %q", s.ID, s.Name, s.MetroStationID)
			}
		}

		rec := s
		rec.Aliases = append([]string{}, s.Aliases...)
		rec.BusStopIDs = append([]string{}, s.BusStopIDs...)

		stopSeen := map[string]bool{}
		routeSeen := map[string]bool{}
		routes := []string{}
		for _, stopID := range rec.BusStopIDs {
			if stopSeen[stopID] {
				return fmt.Errorf("railway station %s lists bus stop %q twice", s.ID, stopID)
			}
			stopSeen[stopID] = true
			stop, ok := busStopByID[stopID]
			if !ok {
				return fmt.Errorf("railway station %s (%s) references unknown bus stop %q", s.ID, s.Name, stopID)
			}
			for _, routeID := range stop.Routes {
				if !routeSeen[routeID] {
					routeSeen[routeID] = true
					routes = append(routes, routeID)
				}
			}
		}
		SortBusRouteIDs(routes)

		keys := make([]string, 0, len(s.Aliases)+3)
		spellings := append([]string{s.ID, s.Name, s.NameEn}, s.Aliases...)
		for _, spelling := range spellings {
			if spelling == "" {
				continue
			}
			key := RailwayStationKey(spelling)
			if key == "" {
				return fmt.Errorf("railway station %s: spelling %q folds to nothing", s.ID, spelling)
			}
			if other, taken := byKey[key]; taken && other != s.ID {
				return fmt.Errorf("railway stations %s and %s both answer to %q; merge them or spell them apart", other, s.ID, spelling)
			}
			byKey[key] = s.ID
			keys = append(keys, key)
		}

		info := models.RailwayStationInfo{RailwayStation: rec, BusRoutes: routes}
		list = append(list, info)
		railByID[s.ID] = info
		keysList = append(keysList, keys)
	}

	railStationList = list
	railStationKeys = keysList
	railStationByID = railByID
	railStationIDByKey = byKey
	return nil
}

// RailwayStations returns every indexed railway station in dataset order.
// Snapshot of the store; the slice is shared and must be treated as read-only.
func RailwayStations() []models.RailwayStationInfo { return railStationList }

// RailwayStationKeys returns the folded spellings of RailwayStations()[i].
// Shared; treat as read-only.
func RailwayStationKeys(i int) []string { return railStationKeys[i] }

func RailwayStationByID(id string) (models.RailwayStationInfo, bool) {
	s, ok := railStationByID[id]
	return s, ok
}

func RailwayStationByName(name string) (models.RailwayStationInfo, bool) {
	id, ok := railStationIDByKey[RailwayStationKey(name)]
	if !ok {
		return models.RailwayStationInfo{}, false
	}
	return railStationByID[id], true
}
