package services

import (
	"log"
	"time"
)

const (
	refreshRetryFirst = 5 * time.Second
	refreshRetryMax   = 6 * time.Hour
)

// keepFresh runs refresh in a background goroutine, then again every interval.
// A failure retries with exponential backoff rather than waiting for the next
// interval, so one network blip at boot cannot leave a cache cold for months.
func keepFresh(name string, every time.Duration, refresh func() error) {
	go func() {
		wait := refreshRetryFirst
		for {
			if err := refresh(); err != nil {
				log.Printf("%s: refresh failed, retrying in %s: %v", name, wait, err)
				time.Sleep(wait)
				wait = min(wait*2, refreshRetryMax)
				continue
			}
			wait = refreshRetryFirst
			time.Sleep(every)
		}
	}()
}
