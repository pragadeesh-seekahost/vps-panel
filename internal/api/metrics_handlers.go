package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
)

var ranges = map[string]time.Duration{
	"1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour,
	"7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "1y": 365 * 24 * time.Hour,
}

// Allowed series: the fixed names, or a filesystem series with a mount
// point (or * for all mounts).
var seriesName = regexp.MustCompile(`^([a-z]+\.[a-z0-9_]+)(:(\*|/[^\x00-\x1f]{0,200}))?$`)

const maxPointsPerSeries = 400

type metricsResponse struct {
	Range  string                     `json:"range"`
	Step   int64                      `json:"step"`
	From   int64                      `json:"from"`
	To     int64                      `json:"to"`
	Series map[string][]metrics.Point `json:"series"`
	Mounts []string                   `json:"mounts"`
}

func (s *Server) metricsHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rngName := q.Get("range")
	if rngName == "" {
		rngName = "1h"
	}
	rng, ok := ranges[rngName]
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "range must be one of 1h, 6h, 24h, 7d, 30d, 1y")
		return
	}
	names := strings.Split(q.Get("series"), ",")
	if len(names) == 0 || len(names) > 20 || names[0] == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "give 1 to 20 series")
		return
	}
	for _, n := range names {
		if !seriesName.MatchString(n) {
			writeError(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("invalid series %q", n))
			return
		}
	}
	to := time.Now()
	from := to.Add(-rng)
	tier := metrics.Resolution(rng, maxPointsPerSeries)
	st := s.metrics.Store()
	data, err := st.Query(r.Context(), names, from, to, tier)
	if err != nil {
		s.internalError(w, err)
		return
	}
	mounts, err := st.Mounts(r.Context(), to.Add(-time.Hour))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, metricsResponse{Range: rngName, Step: int64(tier.Step / time.Second),
		From: from.Unix(), To: to.Unix(), Series: data, Mounts: mounts})
}

// metricsLive streams every new sample as a Server-Sent Event.
func (s *Server) metricsLive(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // a stream outlives the server's write timeout
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(smp metrics.Sample) bool {
		b, _ := json.Marshal(smp)
		if _, err := fmt.Fprintf(w, "event: sample\ndata: %s\n\n", b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if latest := s.metrics.Latest(); !latest.Time.IsZero() && !send(latest) {
		return
	}
	ch, cancel := s.metrics.Subscribe()
	defer cancel()
	token, _ := r.Context().Value(ctxToken).(string)
	recheck := time.NewTicker(time.Minute)
	defer recheck.Stop()
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case smp, ok := <-ch:
			if !ok || !send(smp) {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-recheck.C:
			// End the stream once the session expires or is revoked.
			if _, err := s.auth.Authenticate(r.Context(), token); err != nil {
				fmt.Fprint(w, "event: end\ndata: {}\n\n")
				_ = rc.Flush()
				return
			}
		}
	}
}
