package services

import (
	"sync"
	"time"

	"shiraztransport/internal/models"
)

// overpassTTL is how long an Overpass answer is reused. OSM data for a metro
// network changes on the order of months, and the public mirrors ask clients
// not to poll — one fetch a day is plenty.
const overpassTTL = 24 * time.Hour

// OverpassDataset is one cached Overpass result set.
type OverpassDataset struct {
	Kind      string    `json:"kind"`
	Count     int       `json:"count"`
	FetchedAt time.Time `json:"fetched_at"`
	AgeHours  float64   `json:"age_hours"`
	Source    string    `json:"source"`
	Data      any       `json:"data"`
}

type overpassEntry struct {
	data      any
	count     int
	fetchedAt time.Time
}

type overpassSlot struct {
	fetchMu sync.Mutex

	mu    sync.RWMutex
	entry *overpassEntry
}

var (
	overpassMu    sync.Mutex
	overpassSlots = map[string]*overpassSlot{}
)

func slotFor(kind string) *overpassSlot {
	overpassMu.Lock()
	defer overpassMu.Unlock()
	s, ok := overpassSlots[kind]
	if !ok {
		s = &overpassSlot{}
		overpassSlots[kind] = s
	}
	return s
}

func (s *overpassSlot) load() *overpassEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.entry
}

func (s *overpassSlot) store(e *overpassEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entry = e
}

// fetchOverpass returns a cached dataset, refreshing it only once the TTL has
// expired. The per-kind fetch lock is held across the upstream call on purpose:
// it collapses a burst of concurrent requests into a single call instead of
// stampeding the public mirrors.
func fetchOverpass(kind string, fetch func() (any, int, error)) (*OverpassDataset, error) {
	slot := slotFor(kind)

	if e := slot.load(); e != nil && time.Since(e.fetchedAt) <= overpassTTL {
		return datasetOf(kind, e), nil
	}

	slot.fetchMu.Lock()
	defer slot.fetchMu.Unlock()

	e := slot.load()
	if e != nil && time.Since(e.fetchedAt) <= overpassTTL {
		return datasetOf(kind, e), nil
	}

	data, count, err := fetch()
	if err != nil {
		// Serve stale data rather than an error when we have any: a mirror
		// outage should not take a read-only endpoint down.
		if e != nil && e.data != nil {
			return datasetOf(kind, e), nil
		}
		return nil, err
	}

	e = &overpassEntry{data: data, count: count, fetchedAt: time.Now()}
	slot.store(e)
	return datasetOf(kind, e), nil
}

func datasetOf(kind string, e *overpassEntry) *OverpassDataset {
	return &OverpassDataset{
		Kind:      kind,
		Count:     e.count,
		FetchedAt: e.fetchedAt,
		AgeHours:  round2(time.Since(e.fetchedAt).Hours()),
		Source:    "OpenStreetMap via Overpass API (ODbL)",
		Data:      e.data,
	}
}

// OverpassStations returns OSM subway station nodes in the Shiraz bounding box.
func OverpassStations() (*OverpassDataset, error) {
	return fetchOverpass("stations", func() (any, int, error) {
		v, err := NewOverpassService().FetchMetroStations()
		return orEmpty(v, []models.OverpassStation{}), len(v), err
	})
}

// OverpassLines returns OSM subway route relations.
func OverpassLines() (*OverpassDataset, error) {
	return fetchOverpass("lines", func() (any, int, error) {
		v, err := NewOverpassService().FetchMetroLines()
		return orEmpty(v, []models.MetroLine{}), len(v), err
	})
}

// OverpassEntrances returns OSM subway entrance and stop-position nodes.
func OverpassEntrances() (*OverpassDataset, error) {
	return fetchOverpass("entrances", func() (any, int, error) {
		v, err := NewOverpassService().FetchStationEntrances()
		return orEmpty(v, []models.StationEntrance{}), len(v), err
	})
}

// OverpassAmenities returns nearby bus stops, parking, ATMs and taxi ranks.
func OverpassAmenities() (*OverpassDataset, error) {
	return fetchOverpass("amenities", func() (any, int, error) {
		v, err := NewOverpassService().FetchNearbyAmenities()
		return orEmpty(v, []models.NearbyAmenity{}), len(v), err
	})
}

// orEmpty keeps JSON responses as [] rather than null when Overpass returns
// nothing.
func orEmpty[T any](v []T, empty []T) []T {
	if v == nil {
		return empty
	}
	return v
}
