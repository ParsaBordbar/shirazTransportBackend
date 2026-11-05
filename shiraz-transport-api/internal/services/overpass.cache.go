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

// overpassRetryAfter is how long a failed fetch is remembered. Without it every
// waiting request retried the mirrors in turn, so during an outage the nth caller
// in the queue waited n times the 25-second budget, each holding a concurrency slot.
var overpassRetryAfter = 5 * time.Minute

// maxOverpassBody bounds what one mirror can make the process allocate. The
// amenity query is the largest answer, at a few megabytes.
const maxOverpassBody = 32 << 20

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
	// failedAt and lastErr remember the last failed fetch. Guarded by fetchMu.
	failedAt time.Time
	lastErr  error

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
// expired. On a cold cache callers wait on the per-kind fetch lock, which collapses
// a burst into one upstream call instead of stampeding the public mirrors. Once
// there is anything to serve, nobody waits: callers get the stale copy while a
// single request refreshes it, because a read-only endpoint should not stall on an
// upstream that may be down.
func fetchOverpass(kind string, fetch func() (any, int, error)) (*OverpassDataset, error) {
	slot := slotFor(kind)

	e := slot.load()
	if e != nil && time.Since(e.fetchedAt) <= overpassTTL {
		return datasetOf(kind, e), nil
	}

	if e == nil {
		slot.fetchMu.Lock()
	} else if !slot.fetchMu.TryLock() {
		return datasetOf(kind, e), nil
	}
	defer slot.fetchMu.Unlock()

	e = slot.load()
	if e != nil && time.Since(e.fetchedAt) <= overpassTTL {
		return datasetOf(kind, e), nil
	}

	if !slot.failedAt.IsZero() && time.Since(slot.failedAt) < overpassRetryAfter {
		if e != nil {
			return datasetOf(kind, e), nil
		}
		return nil, slot.lastErr
	}

	data, count, err := fetch()
	if err != nil {
		slot.failedAt, slot.lastErr = time.Now(), err
		if e != nil {
			return datasetOf(kind, e), nil
		}
		return nil, err
	}

	slot.failedAt, slot.lastErr = time.Time{}, nil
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

// OverpassStations returns OSM subway station nodes in the city's bounding box.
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
