package store

import (
	"fmt"
	"strings"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/utils"
)

// TerminalKey folds a terminal spelling for lookup, on top of Persian character
// folding, and drops spaces so "ترمینال مدرس" and "ترمینالمدرس" are one key.
func TerminalKey(name string) string {
	return strings.ReplaceAll(utils.FoldPersian(name), " ", "")
}

var (
	terminalList    []models.TerminalInfo
	terminalKeys    [][]string
	terminalByID    map[string]models.TerminalInfo
	terminalIDByKey map[string]string
)

// buildTerminalIndex validates and indexes terminals.json. It runs after the
// bus index, because terminals reference bus stops and inherit their routes.
func buildTerminalIndex() error {
	terminals := configs.Terminals.Terminals

	list := make([]models.TerminalInfo, 0, len(terminals))
	byID := make(map[string]models.TerminalInfo, len(terminals))
	byKey := make(map[string]string, len(terminals)*3)
	keysList := make([][]string, 0, len(terminals))

	for i, t := range terminals {
		if strings.TrimSpace(t.ID) == "" {
			return fmt.Errorf("terminal at position %d has an empty id", i+1)
		}
		if strings.TrimSpace(t.Name) == "" {
			return fmt.Errorf("terminal %s has an empty name", t.ID)
		}
		if _, dup := byID[t.ID]; dup {
			return fmt.Errorf("duplicate terminal id %q", t.ID)
		}
		if (t.Lat == 0) != (t.Lon == 0) {
			return fmt.Errorf("terminal %s (%s) has one coordinate but not the other", t.ID, t.Name)
		}
		if !t.Located() {
			return fmt.Errorf("terminal %s (%s) has no coordinates", t.ID, t.Name)
		}
		if !configs.City.Contains(t.Lat, t.Lon) {
			return fmt.Errorf("terminal %s (%s) is at %.5f,%.5f, outside %s", t.ID, t.Name, t.Lat, t.Lon, configs.City.NameEn)
		}
		switch t.OSMType {
		case "":
			if t.OSMID != 0 {
				return fmt.Errorf("terminal %s (%s) has osm_id %d but no osm_type", t.ID, t.Name, t.OSMID)
			}
		case "node", "way", "relation":
			if t.OSMID <= 0 {
				return fmt.Errorf("terminal %s (%s) has osm_type %q but no positive osm_id", t.ID, t.Name, t.OSMType)
			}
		default:
			return fmt.Errorf("terminal %s (%s) has unknown osm_type %q (want node, way or relation)", t.ID, t.Name, t.OSMType)
		}

		rec := t
		rec.Aliases = append([]string{}, t.Aliases...)
		rec.BusStopIDs = append([]string{}, t.BusStopIDs...)

		stopSeen := map[string]bool{}
		routeSeen := map[string]bool{}
		routes := []string{}
		for _, stopID := range rec.BusStopIDs {
			if stopSeen[stopID] {
				return fmt.Errorf("terminal %s lists bus stop %q twice", t.ID, stopID)
			}
			stopSeen[stopID] = true
			stop, ok := busStopByID[stopID]
			if !ok {
				return fmt.Errorf("terminal %s (%s) references unknown bus stop %q", t.ID, t.Name, stopID)
			}
			for _, routeID := range stop.Routes {
				if !routeSeen[routeID] {
					routeSeen[routeID] = true
					routes = append(routes, routeID)
				}
			}
		}
		SortBusRouteIDs(routes)

		keys := make([]string, 0, len(t.Aliases)+3)
		spellings := append([]string{t.ID, t.Name, t.NameEn}, t.Aliases...)
		for _, spelling := range spellings {
			if spelling == "" {
				continue
			}
			key := TerminalKey(spelling)
			if key == "" {
				return fmt.Errorf("terminal %s: spelling %q folds to nothing", t.ID, spelling)
			}
			if other, taken := byKey[key]; taken && other != t.ID {
				return fmt.Errorf("terminals %s and %s both answer to %q; merge them or spell them apart", other, t.ID, spelling)
			}
			byKey[key] = t.ID
			keys = append(keys, key)
		}

		info := models.TerminalInfo{Terminal: rec, BusRoutes: routes}
		list = append(list, info)
		byID[t.ID] = info
		keysList = append(keysList, keys)
	}

	terminalList = list
	terminalKeys = keysList
	terminalByID = byID
	terminalIDByKey = byKey
	return nil
}

// Terminals returns every indexed terminal in dataset order. Snapshot of the
// store; the slice is shared and must be treated as read-only.
func Terminals() []models.TerminalInfo { return terminalList }

// TerminalKeys returns the folded spellings of Terminals()[i]. Shared; treat
// as read-only.
func TerminalKeys(i int) []string { return terminalKeys[i] }

func TerminalByID(id string) (models.TerminalInfo, bool) {
	t, ok := terminalByID[id]
	return t, ok
}

func TerminalByName(name string) (models.TerminalInfo, bool) {
	id, ok := terminalIDByKey[TerminalKey(name)]
	if !ok {
		return models.TerminalInfo{}, false
	}
	return terminalByID[id], true
}
