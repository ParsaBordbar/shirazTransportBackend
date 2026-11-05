package services

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A burst against a cold cache during an outage makes one upstream attempt, and
// callers arriving during the cool-down fail fast instead of each retrying.
func TestOverpassOutageDoesNotQueueRetries(t *testing.T) {
	var calls atomic.Int32
	fail := func() (any, int, error) {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		return nil, 0, errors.New("mirrors down")
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := fetchOverpass("test-outage", fail); err == nil {
				t.Error("want the upstream error while nothing is cached")
			}
		}()
	}
	wg.Wait()

	if n := calls.Load(); n != 1 {
		t.Errorf("upstream called %d times, want 1", n)
	}
}

func expireOverpass(kind string) {
	slot := slotFor(kind)
	slot.mu.Lock()
	slot.entry.fetchedAt = time.Now().Add(-2 * overpassTTL)
	slot.mu.Unlock()
}

// With a stale copy in hand nobody waits on a refresh, a failed refresh is not
// repeated by the next request, and the stale copy keeps being served.
func TestOverpassServesStaleWithoutWaiting(t *testing.T) {
	const kind = "test-stale"
	if _, err := fetchOverpass(kind, func() (any, int, error) { return "v1", 1, nil }); err != nil {
		t.Fatal(err)
	}
	expireOverpass(kind)

	release := make(chan struct{})
	started := make(chan struct{})
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		d, err := fetchOverpass(kind, func() (any, int, error) {
			calls.Add(1)
			close(started)
			<-release
			return nil, 0, errors.New("mirrors down")
		})
		if err != nil || d.Data != "v1" {
			t.Errorf("refreshing caller: got %+v, %v; want stale v1", d, err)
		}
	}()
	<-started

	begin := time.Now()
	d, err := fetchOverpass(kind, func() (any, int, error) {
		t.Error("second fetch started while one is running")
		return nil, 0, nil
	})
	if err != nil || d.Data != "v1" {
		t.Errorf("concurrent caller: got %+v, %v; want stale v1", d, err)
	}
	if time.Since(begin) > 20*time.Millisecond {
		t.Errorf("concurrent caller waited %s for a refresh", time.Since(begin))
	}
	close(release)
	<-done

	d, err = fetchOverpass(kind, func() (any, int, error) {
		t.Error("fetch retried inside the cool-down")
		return nil, 0, nil
	})
	if err != nil || d.Data != "v1" {
		t.Errorf("after the failure: got %+v, %v; want stale v1", d, err)
	}
}

func TestOverpassRetriesAfterTheCoolDown(t *testing.T) {
	const kind = "test-cooldown"
	prev := overpassRetryAfter
	overpassRetryAfter = 0
	t.Cleanup(func() { overpassRetryAfter = prev })

	if _, err := fetchOverpass(kind, func() (any, int, error) { return nil, 0, errors.New("down") }); err == nil {
		t.Fatal("want an error")
	}
	d, err := fetchOverpass(kind, func() (any, int, error) { return "v2", 1, nil })
	if err != nil || d.Data != "v2" {
		t.Errorf("got %+v, %v; want the retry to succeed", d, err)
	}
}
