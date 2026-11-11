package api

import (
	"bufio"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// sourcePanelAuth is the panel's own sign-in failure log (auth.log), read
// here rather than through the agent because the panel writes it.
const sourcePanelAuth = "panel-auth"

type logSource struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (s *Server) logSources(w http.ResponseWriter, r *http.Request) {
	out := []logSource{{"", "All system logs"}, {sourcePanelAuth, "Panel sign-in failures"}}
	var units agentproto.LogUnitsResult
	if err := s.agent.Call(r.Context(), agentproto.OpLogsUnits, struct{}{}, &units); err != nil {
		s.agentError(w, err)
		return
	}
	for _, u := range units.Units {
		out = append(out, logSource{u, u})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out})
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 200
	}
	priority := 6
	if p := q.Get("priority"); p != "" {
		priority, _ = strconv.Atoi(p)
	}
	if q.Get("source") == sourcePanelAuth {
		entries, err := readAuthLog(s.authLogPath, q.Get("search"), limit)
		if err != nil {
			s.internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, agentproto.JournalResult{Entries: entries})
		return
	}
	var res agentproto.JournalResult
	err := s.agent.Call(r.Context(), agentproto.OpLogsJournal, agentproto.JournalParams{
		Unit: q.Get("source"), Priority: priority, Since: q.Get("since"),
		Search: q.Get("search"), Limit: limit, AfterCursor: q.Get("after"),
	}, &res)
	if err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// readAuthLog returns the last limit lines of the panel's auth log that
// contain search, as journal-style entries (oldest first).
func readAuthLog(path, search string, limit int) ([]agentproto.JournalEntry, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	entries := []agentproto.JournalEntry{}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) || path == "" {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	search = strings.ToLower(search)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if search != "" && !strings.Contains(strings.ToLower(line), search) {
			continue
		}
		e := agentproto.JournalEntry{Unit: "skpanel", Ident: "skpanel-auth", Priority: 4, Message: line}
		if ts, rest, ok := strings.Cut(line, " "); ok {
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				e.Time, e.Message = t.UnixMilli(), strings.TrimPrefix(rest, "skpanel: ")
			}
		}
		entries = append(entries, e)
		if len(entries) > limit {
			entries = entries[1:]
		}
	}
	return entries, sc.Err()
}
