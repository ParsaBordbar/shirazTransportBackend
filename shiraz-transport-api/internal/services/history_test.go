package services

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
)

func startTestHistory(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	srv := miniredis.RunT(t)

	prev := configs.Env
	configs.Env.RedisURL = "redis://" + srv.Addr()
	configs.Env.HistorySecret = ""
	configs.Env.HistoryMaxEntries = 5
	configs.Env.HistoryTTLDays = 90
	if err := StartHistory(); err != nil {
		t.Fatalf("StartHistory: %v", err)
	}
	t.Cleanup(func() {
		StopHistory()
		configs.Env = prev
	})

	deadline := time.Now().Add(5 * time.Second)
	for HistoryStatus() != "ok" {
		if time.Now().After(deadline) {
			t.Fatalf("history never became ready: status %q", HistoryStatus())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return srv
}

func mustMint(t *testing.T) string {
	t.Helper()
	tok, err := MintHistoryToken()
	if err != nil {
		t.Fatalf("MintHistoryToken: %v", err)
	}
	return tok.Token
}

func metro(origin, dest string) models.HistoryInput {
	return models.HistoryInput{Mode: HistoryModeMetro, Origin: origin, Dest: dest}
}

func TestHistoryDisabledWithoutRedis(t *testing.T) {
	StopHistory()
	if got := HistoryStatus(); got != "disabled" {
		t.Fatalf("status = %q, want disabled", got)
	}
	if _, err := MintHistoryToken(); !errors.Is(err, ErrHistoryDisabled) {
		t.Errorf("mint without Redis: err = %v, want ErrHistoryDisabled", err)
	}
	if _, err := ListHistory(context.Background(), "x", 0); !errors.Is(err, ErrHistoryDisabled) {
		t.Errorf("list without Redis: err = %v, want ErrHistoryDisabled", err)
	}
}

func TestHistorySecretIsGeneratedOnceAndReused(t *testing.T) {
	srv := startTestHistory(t)

	secret, err := srv.Get(configs.City.RedisPrefix + "secret")
	if err != nil {
		t.Fatalf("secret not stored in Redis: %v", err)
	}
	if raw, err := hex.DecodeString(secret); err != nil || len(raw) != historySecretBytes {
		t.Fatalf("stored secret %q is not %d hex bytes", secret, historySecretBytes)
	}

	tok := mustMint(t)
	if keys := srv.Keys(); len(keys) != 1 {
		t.Errorf("after minting, Redis holds %v; want only the secret", keys)
	}

	StopHistory()
	if err := StartHistory(); err != nil {
		t.Fatal(err)
	}
	for HistoryStatus() != "ok" {
		time.Sleep(10 * time.Millisecond)
	}
	if again, _ := srv.Get(configs.City.RedisPrefix + "secret"); again != secret {
		t.Fatal("restart replaced the secret; every issued token would be invalid")
	}
	if _, err := RecordHistory(context.Background(), tok, metro("L1-01", "L1-05")); err != nil {
		t.Errorf("token minted before the restart rejected after it: %v", err)
	}
}

func TestHistoryTokenTamperingIsRejected(t *testing.T) {
	startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)
	id, tag, _ := strings.Cut(tok, ".")

	bad := map[string]string{
		"empty":         "",
		"garbage":       "not-a-token",
		"no tag":        id,
		"flipped tag":   id + "." + flipHex(tag),
		"flipped id":    flipHex(id) + "." + tag,
		"short id":      id[:10] + "." + tag,
		"foreign token": strings.Repeat("ab", historyIDBytes) + "." + strings.Repeat("cd", historyMACBytes),
	}
	for name, t2 := range bad {
		if _, err := ListHistory(ctx, t2, 0); !errors.Is(err, ErrHistoryBadToken) {
			t.Errorf("%s: err = %v, want ErrHistoryBadToken", name, err)
		}
		if _, err := RecordHistory(ctx, t2, metro("L1-01", "L1-05")); !errors.Is(err, ErrHistoryBadToken) {
			t.Errorf("%s (write): err = %v, want ErrHistoryBadToken", name, err)
		}
	}
	if _, err := ListHistory(ctx, tok, 0); err != nil {
		t.Errorf("genuine token rejected: %v", err)
	}
}

func flipHex(s string) string {
	b := []byte(s)
	if b[0] == '0' {
		b[0] = '1'
	} else {
		b[0] = '0'
	}
	return string(b)
}

func TestHistoryRejectsBadEntriesBeforeStoring(t *testing.T) {
	srv := startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)

	cases := []models.HistoryInput{
		{Mode: "metro", Origin: "L1-01"},
		{Mode: "metro", Origin: "L1-01", Dest: "NOPE"},
		{Mode: "metro", Origin: "L1-01", Dest: "L1-01"},
		{Mode: "tram", Origin: "L1-01", Dest: "L1-05"},
		{Mode: "bus", Origin: "L1-01", Dest: "BS-020"},
		{Mode: "bus", Origin: "BS-001", Dest: "BS-001"},
		{Mode: "bus", Origin: "ایستگاه", Dest: "BS-020"},
	}
	for _, in := range cases {
		if _, err := RecordHistory(ctx, tok, in); err == nil {
			t.Errorf("%+v was accepted", in)
		}
	}
	if keys := srv.Keys(); len(keys) != 1 {
		t.Errorf("rejected entries created keys: %v", keys)
	}
}

func TestHistoryListsNewestFirstAndResolvesNames(t *testing.T) {
	startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)

	if _, err := RecordHistory(ctx, tok, metro("L1-01", "L1-05")); err != nil {
		t.Fatal(err)
	}
	e, err := RecordHistory(ctx, tok, models.HistoryInput{Mode: HistoryModeBus, Origin: "BS-001", Dest: "شهرک گلستان"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.Dest.ID, "BS-") || e.Dest.Name == "" {
		t.Errorf("bus dest not resolved to a stop: %+v", e.Dest)
	}

	out, err := ListHistory(ctx, tok, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Entries) != 2 {
		t.Fatalf("count = %d, want 2", out.Count)
	}
	if out.Entries[0].Mode != HistoryModeBus || out.Entries[1].Mode != HistoryModeMetro {
		t.Errorf("not newest first: %+v", out.Entries)
	}
	m := out.Entries[1]
	if m.Origin.Name == "" || m.Origin.NameEn == "" || m.Dest.Name == "" {
		t.Errorf("metro names not resolved: %+v", m)
	}
	if _, err := time.Parse(time.RFC3339, m.At); err != nil {
		t.Errorf("at = %q is not RFC 3339", m.At)
	}

	if lim, _ := ListHistory(ctx, tok, 1); lim.Count != 1 {
		t.Errorf("limit=1 returned %d", lim.Count)
	}
}

func TestHistoryDedupesTheNewestRouteAndTrims(t *testing.T) {
	srv := startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)

	for range 3 {
		if _, err := RecordHistory(ctx, tok, metro("L1-01", "L1-05")); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := ListHistory(ctx, tok, 0)
	if out.Count != 1 {
		t.Fatalf("re-recording the same trip produced %d entries, want 1", out.Count)
	}

	if _, err := RecordHistory(ctx, tok, models.HistoryInput{Mode: HistoryModeMetro, Origin: "L1-01", Dest: "L1-05", Wheelchair: true}); err != nil {
		t.Fatal(err)
	}
	if out, _ = ListHistory(ctx, tok, 0); out.Count != 2 {
		t.Fatalf("wheelchair variant collapsed into the plain one: %d entries", out.Count)
	}

	for _, d := range []string{"L1-02", "L1-03", "L1-04", "L1-06", "L1-07"} {
		if _, err := RecordHistory(ctx, tok, metro("L1-01", d)); err != nil {
			t.Fatal(err)
		}
	}
	out, _ = ListHistory(ctx, tok, 0)
	if out.Count != 5 {
		t.Fatalf("count = %d, want the cap of 5", out.Count)
	}
	if out.Entries[0].Dest.ID != "L1-07" {
		t.Errorf("newest should be L1-07, got %s", out.Entries[0].Dest.ID)
	}
	for _, e := range out.Entries {
		if e.Dest.ID == "L1-05" && !e.Wheelchair {
			t.Error("the oldest entry survived the trim")
		}
	}
	if n := len(srv.Keys()); n != 2 {
		t.Errorf("Redis holds %d keys, want secret + one list", n)
	}
}

func TestHistoryFrequentRanksByCountThenRecency(t *testing.T) {
	startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)

	seq := []string{"L1-02", "L1-03", "L1-02", "L1-04", "L1-02", "L1-03"}
	for _, d := range seq {
		if _, err := RecordHistory(ctx, tok, metro("L1-01", d)); err != nil {
			t.Fatal(err)
		}
	}
	out, err := FrequentHistory(ctx, tok, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(out.Routes))
	for i, r := range out.Routes {
		got[i] = r.Dest.ID + "x" + itoa(r.Times)
	}
	want := "L1-03x2 L1-02x2 L1-04x1"
	if strings.Join(got, " ") != want {
		t.Errorf("frequent = %v, want %s", got, want)
	}
	if top, _ := FrequentHistory(ctx, tok, 1); top.Count != 1 {
		t.Errorf("limit=1 returned %d", top.Count)
	}
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestHistoryClearForgetsButKeepsTheToken(t *testing.T) {
	srv := startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)

	if _, err := RecordHistory(ctx, tok, metro("L1-01", "L1-05")); err != nil {
		t.Fatal(err)
	}
	if err := ClearHistory(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if out, _ := ListHistory(ctx, tok, 0); out.Count != 0 {
		t.Errorf("history not cleared: %d entries", out.Count)
	}
	if n := len(srv.Keys()); n != 1 {
		t.Errorf("clear left %d keys, want only the secret", n)
	}
	if _, err := RecordHistory(ctx, tok, metro("L1-01", "L1-05")); err != nil {
		t.Errorf("token unusable after clear: %v", err)
	}
	if err := ClearHistory(ctx, mustMint(t)); err != nil {
		t.Errorf("clearing a fresh token: %v", err)
	}
}

func TestHistoryExpiresWhenIdleAndReadsRefreshIt(t *testing.T) {
	srv := startTestHistory(t)
	ctx := context.Background()
	tok := mustMint(t)
	h := history.Load()
	id, _ := h.verifyToken(tok)
	key := h.key(id)

	if _, err := RecordHistory(ctx, tok, metro("L1-01", "L1-05")); err != nil {
		t.Fatal(err)
	}
	if ttl := srv.TTL(key); ttl <= 0 || ttl > h.ttl {
		t.Fatalf("ttl = %s, want (0, %s]", ttl, h.ttl)
	}

	srv.FastForward(h.ttl - time.Hour)
	if _, err := ListHistory(ctx, tok, 0); err != nil {
		t.Fatal(err)
	}
	if ttl := srv.TTL(key); ttl < h.ttl-time.Minute {
		t.Errorf("read did not refresh the expiry: ttl = %s", ttl)
	}

	srv.FastForward(h.ttl + time.Second)
	if srv.Exists(key) {
		t.Error("idle history survived past its TTL")
	}
	if out, _ := ListHistory(ctx, tok, 0); out.Count != 0 {
		t.Errorf("expired history still listed %d entries", out.Count)
	}
}

func TestHistoryTokensAreUnique(t *testing.T) {
	startTestHistory(t)
	seen := map[string]bool{}
	for range 100 {
		tok := mustMint(t)
		if seen[tok] {
			t.Fatal("duplicate token minted")
		}
		seen[tok] = true
	}
}

// Hex decoding accepts either case, but one token must keep one Redis key, or its
// holder could mint a new key per capitalisation of the same token.
func TestHistoryTokenCaseDoesNotChangeItsKey(t *testing.T) {
	startTestHistory(t)
	tok := mustMint(t)

	_, lower, err := authorize(tok)
	if err != nil {
		t.Fatal(err)
	}
	_, upper, err := authorize(strings.ToUpper(tok))
	if err != nil {
		t.Fatal(err)
	}
	if lower != upper {
		t.Errorf("keys differ: %q and %q", lower, upper)
	}
}
