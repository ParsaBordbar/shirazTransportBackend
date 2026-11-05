package routes

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

// Fiber hands out strings that alias the request buffer, and that buffer is
// reused for the connection's next request. A cache that keeps such a string as
// a key, or caches a value built from one, later reads whatever some other
// client sent. It takes concurrent keep-alive connections to see it: one
// connection on its own keeps rewriting the same bytes it already holds.
func TestCachedAnswersSurviveConcurrentConnections(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := fiber.New(fiber.Config{DisableStartupMessage: true})
	Register(srv)
	go srv.Listener(ln) //nolint:errcheck // ended by Shutdown below
	defer srv.Shutdown()

	base := "http://" + ln.Addr().String() + "/api/v2/geojson?line="
	lines := []string{"line1", "line2", "line3", "line4"}

	var wrong, total atomic.Int64
	var sample atomic.Value
	var wg sync.WaitGroup
	deadline := time.Now().Add(1500 * time.Millisecond)
	for worker := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 1}}
			for i := worker; time.Now().Before(deadline); i++ {
				line := lines[i%len(lines)]
				resp, err := client.Get(base + line)
				if err != nil {
					return
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				var fc struct {
					Features []struct {
						Properties struct {
							LineID string `json:"line_id"`
						} `json:"properties"`
					} `json:"features"`
				}
				total.Add(1)
				if err := json.Unmarshal(body, &fc); err != nil || len(fc.Features) == 0 {
					wrong.Add(1)
					sample.Store(fmt.Sprintf("%s: unparsable (%v)", line, err))
					continue
				}
				for _, f := range fc.Features {
					if f.Properties.LineID != line {
						wrong.Add(1)
						sample.Store(fmt.Sprintf("asked for %s, got a feature on %q", line, f.Properties.LineID))
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	if n := wrong.Load(); n > 0 {
		t.Errorf("%d of %d answers were wrong, e.g. %v", n, total.Load(), sample.Load())
	}
	t.Logf("%d requests checked", total.Load())
}
