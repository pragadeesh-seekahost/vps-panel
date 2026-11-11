package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadRetries(t *testing.T) {
	saved := downloadBackoff
	downloadBackoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { downloadBackoff = saved })
	var hits atomic.Int32
	failFirst := int32(2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch r.URL.Path {
		case "/flaky":
			if n <= failFirst {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.Write([]byte("payload"))
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/big":
			w.Write([]byte(strings.Repeat("x", 100)))
		case "/down":
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	// A server that fails twice and then answers: the third try wins.
	body, err := download(ctx, srv.URL+"/flaky", 1<<20, 5*time.Second)
	if err != nil || string(body) != "payload" || hits.Load() != 3 {
		t.Fatalf("flaky: %q %v after %d tries", body, err, hits.Load())
	}
	// A 404 is not tried again.
	hits.Store(0)
	if _, err := download(ctx, srv.URL+"/missing", 1<<20, 5*time.Second); err == nil || hits.Load() != 1 || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("missing: %v after %d tries", err, hits.Load())
	}
	// Too large is refused, not cut short.
	hits.Store(0)
	if _, err := download(ctx, srv.URL+"/big", 10, 5*time.Second); err == nil || hits.Load() != 1 || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("big: %v after %d tries", err, hits.Load())
	}
	// A server that stays down: every try, then the last error.
	hits.Store(0)
	if _, err := download(ctx, srv.URL+"/down", 1<<20, 5*time.Second); err == nil || hits.Load() != 4 || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("down: %v after %d tries", err, hits.Load())
	}
	// A server nobody answers on (a closed port) is a network error, retried.
	closed := httptest.NewServer(http.NotFoundHandler())
	url := closed.URL
	closed.Close()
	start := time.Now()
	if _, err := download(ctx, url, 1<<20, time.Second); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("closed: %v", err)
	}
	// Cancelling stops the waiting.
	downloadBackoff = []time.Duration{time.Hour}
	cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	hits.Store(0)
	if _, err := download(cctx, srv.URL+"/down", 1<<20, 5*time.Second); err == nil || hits.Load() != 1 {
		t.Fatalf("cancelled: %v after %d tries", err, hits.Load())
	}
}
