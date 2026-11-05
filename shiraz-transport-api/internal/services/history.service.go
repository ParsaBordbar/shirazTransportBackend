package services

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
	"shiraztransport/internal/store"
)

const (
	HistoryModeMetro = "metro"
	HistoryModeBus   = "bus"

	HistoryTokenHeader = "X-History-Token"

	historyIDBytes     = 16
	historyMACBytes    = 16
	historySecretBytes = 32

	historyTimeout = 2 * time.Second

	historyPingCache = 5 * time.Second
)

var (
	ErrHistoryDisabled    = errors.New("route history is not enabled on this server")
	ErrHistoryUnavailable = errors.New("route history store is unavailable")
	ErrHistoryBadToken    = errors.New("invalid or missing history token")
	ErrHistoryBadEntry    = errors.New("invalid history entry")
)

type historyStore struct {
	rdb        *redis.Client
	prefix     string // namespaces this city's keys in a possibly shared Redis
	maxEntries int
	ttl        time.Duration
	secret     atomic.Pointer[[]byte]
	stop       chan struct{}

	pingMu sync.Mutex
	pingAt time.Time
	pingOK bool
}

var history atomic.Pointer[historyStore]

func StartHistory() error {
	StopHistory()

	env := configs.Env
	if env.RedisURL == "" {
		log.Print("route history disabled (REDIS_URL unset)")
		return nil
	}
	opt, err := redis.ParseURL(env.RedisURL)
	if err != nil {
		return fmt.Errorf("REDIS_URL: %w", err)
	}
	opt.DialTimeout = historyTimeout
	opt.ReadTimeout = historyTimeout
	opt.WriteTimeout = historyTimeout
	opt.PoolSize = 8

	h := &historyStore{
		rdb:        redis.NewClient(opt),
		prefix:     configs.City.RedisPrefix,
		maxEntries: env.HistoryMaxEntries,
		ttl:        time.Duration(env.HistoryTTLDays) * 24 * time.Hour,
		stop:       make(chan struct{}),
	}
	history.Store(h)

	if env.HistorySecret != "" {
		s := []byte(env.HistorySecret)
		h.secret.Store(&s)
		log.Print("route history: using HISTORY_SECRET from the environment")
		return nil
	}
	go h.resolveSecret()
	return nil
}

func StopHistory() {
	if h := history.Swap(nil); h != nil {
		close(h.stop)
		_ = h.rdb.Close()
	}
}

func (h *historyStore) resolveSecret() {
	delay := time.Second
	for {
		if err := h.loadOrCreateSecret(); err == nil {
			log.Print("route history: ready")
			return
		} else {
			log.Printf("route history: secret not ready (%v); retrying in %s", err, delay)
		}
		select {
		case <-h.stop:
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}

func (h *historyStore) loadOrCreateSecret() error {
	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()

	fresh := make([]byte, historySecretBytes)
	if _, err := rand.Read(fresh); err != nil {
		return err
	}
	key := h.secretKey()
	if err := h.rdb.SetNX(ctx, key, hex.EncodeToString(fresh), 0).Err(); err != nil {
		return err
	}
	stored, err := h.rdb.Get(ctx, key).Result()
	if err != nil {
		return err
	}
	secret, err := hex.DecodeString(stored)
	if err != nil || len(secret) == 0 {
		return fmt.Errorf("%s in Redis is not a hex secret", key)
	}
	h.secret.Store(&secret)
	return nil
}

func ready() (*historyStore, error) {
	h := history.Load()
	if h == nil {
		return nil, ErrHistoryDisabled
	}
	if h.secret.Load() == nil {
		return nil, ErrHistoryUnavailable
	}
	return h, nil
}

func HistoryStatus() string {
	h := history.Load()
	switch {
	case h == nil:
		return "disabled"
	case h.secret.Load() == nil:
		return "connecting"
	case h.reachable():
		return "ok"
	}
	return "unreachable"
}

func (h *historyStore) reachable() bool {
	h.pingMu.Lock()
	defer h.pingMu.Unlock()
	if time.Since(h.pingAt) < historyPingCache {
		return h.pingOK
	}
	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()
	h.pingOK = h.rdb.Ping(ctx).Err() == nil
	h.pingAt = time.Now()
	return h.pingOK
}

func (h *historyStore) mintToken() (string, error) {
	id := make([]byte, historyIDBytes)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	return hex.EncodeToString(id) + "." + hex.EncodeToString(h.tag(id)), nil
}

func (h *historyStore) tag(id []byte) []byte {
	mac := hmac.New(sha256.New, *h.secret.Load())
	mac.Write(id)
	return mac.Sum(nil)[:historyMACBytes]
}

func (h *historyStore) verifyToken(token string) (string, bool) {
	idHex, tagHex, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || len(idHex) != historyIDBytes*2 || len(tagHex) != historyMACBytes*2 {
		return "", false
	}
	id, err := hex.DecodeString(idHex)
	if err != nil {
		return "", false
	}
	tag, err := hex.DecodeString(tagHex)
	if err != nil {
		return "", false
	}
	if !hmac.Equal(tag, h.tag(id)) {
		return "", false
	}
	// Hex decoding accepts either case; re-encode so a token has one key.
	return hex.EncodeToString(id), true
}

func (h *historyStore) key(id string) string { return h.prefix + id }

func (h *historyStore) secretKey() string { return h.prefix + "secret" }

func authorize(token string) (*historyStore, string, error) {
	h, err := ready()
	if err != nil {
		return nil, "", err
	}
	id, ok := h.verifyToken(token)
	if !ok {
		return nil, "", ErrHistoryBadToken
	}
	return h, h.key(id), nil
}

func MintHistoryToken() (models.HistoryToken, error) {
	h, err := ready()
	if err != nil {
		return models.HistoryToken{}, err
	}
	tok, err := h.mintToken()
	if err != nil {
		return models.HistoryToken{}, err
	}
	return models.HistoryToken{
		Token:          tok,
		Header:         HistoryTokenHeader,
		MaxEntries:     h.maxEntries,
		IdleExpiryDays: int(h.ttl / (24 * time.Hour)),
	}, nil
}

type storedEntry struct {
	Mode       string `json:"m"`
	Origin     string `json:"o"`
	Dest       string `json:"d"`
	Wheelchair bool   `json:"w,omitempty"`
	At         int64  `json:"t"`
}

func (e storedEntry) routeKey() string {
	k := e.Mode + "|" + e.Origin + "|" + e.Dest
	if e.Wheelchair {
		k += "|w"
	}
	return k
}

func normalizeEntry(in models.HistoryInput) (storedEntry, error) {
	e := storedEntry{
		Mode:   strings.ToLower(strings.TrimSpace(in.Mode)),
		Origin: strings.TrimSpace(in.Origin),
		Dest:   strings.TrimSpace(in.Dest),
	}
	if e.Origin == "" || e.Dest == "" {
		return e, fmt.Errorf("%w: origin and dest are required", ErrHistoryBadEntry)
	}
	switch e.Mode {
	case HistoryModeMetro:
		for _, id := range []string{e.Origin, e.Dest} {
			if _, ok := store.StationByID(id); !ok {
				return e, fmt.Errorf("%w: unknown metro station %q", ErrHistoryBadEntry, id)
			}
		}
		e.Wheelchair = in.Wheelchair
	case HistoryModeBus:
		from, err := ResolveBusStop(e.Origin)
		if err != nil {
			return e, err
		}
		to, err := ResolveBusStop(e.Dest)
		if err != nil {
			return e, err
		}
		e.Origin, e.Dest = from.ID, to.ID
	default:
		return e, fmt.Errorf("%w: mode must be %q or %q", ErrHistoryBadEntry, HistoryModeMetro, HistoryModeBus)
	}
	if e.Origin == e.Dest {
		return e, fmt.Errorf("%w: origin and dest are the same place", ErrHistoryBadEntry)
	}
	return e, nil
}

func present(e storedEntry) models.HistoryEntry {
	place := func(id string) models.HistoryPlace {
		p := models.HistoryPlace{ID: id}
		switch e.Mode {
		case HistoryModeMetro:
			if s, ok := store.StationByID(id); ok {
				p.Name, p.NameEn = s.Name, s.NameEn
			}
		case HistoryModeBus:
			if s, ok := store.BusStopByID(id); ok {
				p.Name = s.Name
			}
		}
		return p
	}
	return models.HistoryEntry{
		Mode:       e.Mode,
		Origin:     place(e.Origin),
		Dest:       place(e.Dest),
		Wheelchair: e.Wheelchair,
		At:         time.Unix(e.At, 0).UTC().Format(time.RFC3339),
	}
}

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, historyTimeout)
}

func RecordHistory(ctx context.Context, token string, in models.HistoryInput) (models.HistoryEntry, error) {
	h, key, err := authorize(token)
	if err != nil {
		return models.HistoryEntry{}, err
	}
	e, err := normalizeEntry(in)
	if err != nil {
		return models.HistoryEntry{}, err
	}
	e.At = time.Now().Unix()

	raw, err := json.Marshal(e)
	if err != nil {
		return models.HistoryEntry{}, err
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var head storedEntry
	replace := false
	if s, err := h.rdb.LIndex(ctx, key, 0).Result(); err == nil {
		replace = json.Unmarshal([]byte(s), &head) == nil && head.routeKey() == e.routeKey()
	} else if !errors.Is(err, redis.Nil) {
		return models.HistoryEntry{}, fmt.Errorf("%w: %v", ErrHistoryUnavailable, err)
	}

	pipe := h.rdb.TxPipeline()
	if replace {
		pipe.LSet(ctx, key, 0, raw)
	} else {
		pipe.LPush(ctx, key, raw)
		pipe.LTrim(ctx, key, 0, int64(h.maxEntries-1))
	}
	pipe.Expire(ctx, key, h.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return models.HistoryEntry{}, fmt.Errorf("%w: %v", ErrHistoryUnavailable, err)
	}
	return present(e), nil
}

func readAll(ctx context.Context, token string) ([]storedEntry, error) {
	h, key, err := authorize(token)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	pipe := h.rdb.Pipeline()
	rng := pipe.LRange(ctx, key, 0, int64(h.maxEntries-1))
	pipe.Expire(ctx, key, h.ttl)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("%w: %v", ErrHistoryUnavailable, err)
	}
	raws := rng.Val()
	out := make([]storedEntry, 0, len(raws))
	for _, r := range raws {
		var e storedEntry
		if json.Unmarshal([]byte(r), &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

func ListHistory(ctx context.Context, token string, limit int) (models.HistoryResponse, error) {
	all, err := readAll(ctx, token)
	if err != nil {
		return models.HistoryResponse{}, err
	}
	if limit > 0 && limit < len(all) {
		all = all[:limit]
	}
	entries := make([]models.HistoryEntry, len(all))
	for i, e := range all {
		entries[i] = present(e)
	}
	return models.HistoryResponse{Count: len(entries), Entries: entries}, nil
}

func FrequentHistory(ctx context.Context, token string, limit int) (models.FrequentRoutesResponse, error) {
	all, err := readAll(ctx, token)
	if err != nil {
		return models.FrequentRoutesResponse{}, err
	}

	type bucket struct {
		entry storedEntry
		times int
	}
	var buckets []*bucket
	index := map[string]*bucket{}
	for _, e := range all {
		k := e.routeKey()
		if b, ok := index[k]; ok {
			b.times++
			continue
		}
		b := &bucket{entry: e, times: 1}
		index[k] = b
		buckets = append(buckets, b)
	}
	sort.SliceStable(buckets, func(i, j int) bool {
		if buckets[i].times != buckets[j].times {
			return buckets[i].times > buckets[j].times
		}
		return buckets[i].entry.At > buckets[j].entry.At
	})
	if limit > 0 && limit < len(buckets) {
		buckets = buckets[:limit]
	}
	routes := make([]models.FrequentRoute, len(buckets))
	for i, b := range buckets {
		routes[i] = models.FrequentRoute{HistoryEntry: present(b.entry), Times: b.times}
	}
	return models.FrequentRoutesResponse{Count: len(routes), Routes: routes}, nil
}

func ClearHistory(ctx context.Context, token string) error {
	h, key, err := authorize(token)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	if err := h.rdb.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrHistoryUnavailable, err)
	}
	return nil
}
