package services

import (
	"encoding/json"
	"log"
	"strings"
	"sync"
	"sync/atomic"

	"shiraztransport/internal/store"
)

// Several endpoints answer a question that is a pure function of the embedded
// datasets: /stats, /geojson, /stations/geojson and the per-line GeoJSON all
// return the same bytes until the binary is rebuilt with different JSON. They
// were recomputing that answer — full station scans, per-feature property maps,
// haversine over every hop — on every single request.
//
// The store is immutable between Builds and publishes a generation counter, so
// the result can simply be computed once and handed out afterwards. That turns
// the most expensive read endpoints, which are also the ones the heavy rate
// limiter guards, into a mutex and a copy.
//
// The cached values are shared, so callers must treat them as read-only — the
// same contract store.AllStations() already carries. Handlers only marshal
// them, which is why this is safe.

// memoEntry is one computed value and the generation it was computed against.
type memoEntry[T any] struct {
	gen uint64
	val T
}

// memo caches one value derived from the store, recomputing it only after a new
// store.Build. A hit is a single atomic load, so readers never contend; the mutex
// only makes concurrent misses wait for one build rather than each running it.
type memo[T any] struct {
	mu  sync.Mutex
	cur atomic.Pointer[memoEntry[T]]
}

func (m *memo[T]) get(build func() T) T {
	gen := store.Generation()
	if e := m.cur.Load(); e != nil && e.gen == gen {
		return e.val
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.cur.Load(); e != nil && e.gen == gen {
		return e.val
	}
	e := &memoEntry[T]{gen: gen, val: build()}
	m.cur.Store(e)
	return e.val
}

// keyedMemo is the same thing for values that depend on one string argument,
// such as the optional ?line= filter on the GeoJSON endpoints. The key space is
// bounded by the handlers, which reject unknown line IDs before calling in, so
// this cannot be grown without limit by a caller.
//
// A key often comes straight from c.Query or c.Params, and Fiber strings alias a
// request buffer that is reused for the connection's next request. So the key is
// cloned before it is stored or handed to build: build's result is cached too,
// and it routinely embeds the key (a GeoJSON feature's line_id).
type keyedMemo[T any] struct {
	mu     sync.RWMutex
	gen    uint64
	values map[string]T
}

func (m *keyedMemo[T]) get(key string, build func(string) T) T {
	gen := store.Generation()

	m.mu.RLock()
	if m.values != nil && m.gen == gen {
		if v, ok := m.values[key]; ok {
			m.mu.RUnlock()
			return v
		}
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.values == nil || m.gen != gen {
		m.values = make(map[string]T)
		m.gen = gen
	}
	if v, ok := m.values[key]; ok {
		return v
	}
	key = strings.Clone(key)
	v := build(key)
	m.values[key] = v
	return v
}

// rendered holds the serialised form of the largest cached answers.
var rendered keyedMemo[[]byte]

// Rendered returns value() as JSON, marshalled once per key and store generation.
// A cached value still costs a full marshal on every request: 1.3 ms and nearly
// 10,000 allocations for the bus GeoJSON, which is more than the rest of the
// request put together. The same rule as every memo applies: the key space must be
// closed, so resolve identifiers before forming a key. The bytes are shared and
// must be treated as read-only; nil means the value could not be marshalled.
func Rendered(key string, value func() any) []byte {
	return rendered.get(key, func(string) []byte {
		b, err := json.Marshal(value())
		if err != nil {
			log.Printf("rendering %s: %v", key, err)
			return nil
		}
		return b
	})
}
