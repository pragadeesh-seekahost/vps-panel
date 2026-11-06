package api

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type streamAgent interface {
	Download(ctx context.Context, op string, params any, w io.Writer, result any) error
}

// supportBundle streams a support bundle (secrets removed) built by the agent.
func (s *Server) supportBundle(w http.ResponseWriter, r *http.Request) {
	sa, ok := s.agent.(streamAgent)
	if !ok {
		writeError(w, http.StatusNotImplemented, "unavailable", "support bundles are not available")
		return
	}
	streaming(w)
	host, _ := os.Hostname()
	host = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, host)
	name := "skpanel-support-" + host + "-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	hw := &headerWriter{w: w}
	err := sa.Download(r.Context(), agentproto.OpSupportBundle, nil, hw, nil)
	s.auditAction(r, "support.bundle", "server", nil, err)
	if err != nil && !hw.wrote {
		w.Header().Del("Content-Disposition")
		s.agentError(w, err)
		return
	}
	if err != nil {
		s.log.Warn("support bundle failed mid-stream", "err", err)
		panic(http.ErrAbortHandler)
	}
}
