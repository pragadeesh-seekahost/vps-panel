package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

// panelUnits are the panel's own units, readable in the logs viewer
// (never controllable through service.action).
var panelUnits = []string{"skpanel", "skpanel-agent", "skpanel-update", "skpanel-update-now", "skpanel-firstboot"}

// LogUnits lists every unit the logs viewer may read on this system.
func LogUnits(p *platform.Profile) []string {
	return append(slices.Clone(panelUnits), ManagedUnits(p)...)
}

var (
	journalSince  = map[string]string{"15m": "-15min", "1h": "-1h", "24h": "-24h", "7d": "-7d"}
	journalCursor = regexp.MustCompile(`^[a-zA-Z0-9=;_-]{1,400}$`)
)

const (
	maxJournalEntries = 500
	maxMessageLen     = 1000
)

type journalParams agentproto.JournalParams

func (p journalParams) Validate() error {
	if p.Unit != "" {
		if err := validUnitName(p.Unit); err != nil {
			return err
		}
	}
	if p.Priority < 0 || p.Priority > 7 {
		return errors.New("priority must be 0-7")
	}
	if _, ok := journalSince[p.Since]; !ok && p.Since != "" {
		return errors.New("since must be 15m, 1h, 24h or 7d")
	}
	if utf8.RuneCountInString(p.Search) > 100 || strings.ContainsAny(p.Search, "\x00\n") {
		return errors.New("search must be at most 100 characters on one line")
	}
	if p.Limit < 1 || p.Limit > maxJournalEntries {
		return fmt.Errorf("limit must be 1-%d", maxJournalEntries)
	}
	if p.AfterCursor != "" && !journalCursor.MatchString(p.AfterCursor) {
		return errors.New("invalid cursor")
	}
	return nil
}

// Journal reads the systemd journal with journalctl.
type Journal struct {
	Path string // default "journalctl"
	// Run executes the command; tests replace it.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func (j *Journal) args(p journalParams) []string {
	args := []string{"--no-pager", "--output=json", "--priority=0.." + strconv.Itoa(p.Priority)}
	if p.Unit != "" {
		args = append(args, "--unit="+p.Unit+".service")
	}
	if s := journalSince[p.Since]; s != "" {
		args = append(args, "--since="+s)
	}
	if p.Search != "" {
		// journalctl --grep takes a PCRE2 pattern: quote it so the search is
		// literal; lowercase patterns match case-insensitively.
		args = append(args, "--grep="+strings.ToLower(regexp.QuoteMeta(p.Search)))
	}
	if p.AfterCursor != "" {
		args = append(args, "--after-cursor="+p.AfterCursor, "--lines="+strconv.Itoa(p.Limit))
	} else {
		args = append(args, "--lines="+strconv.Itoa(p.Limit))
	}
	return args
}

func (j *Journal) Read(ctx context.Context, p journalParams) (agentproto.JournalResult, error) {
	bin := j.Path
	if bin == "" {
		bin = "journalctl"
	}
	run := j.Run
	if run == nil {
		run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			var stderr bytes.Buffer
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			// journalctl exits 1 when --grep finds nothing; that is not an error.
			var ee *exec.ExitError
			if errors.As(err, &ee) && ee.ExitCode() == 1 && len(out) == 0 && stderr.Len() == 0 {
				return nil, nil
			}
			if err != nil {
				return nil, fmt.Errorf("journalctl: %w: %s", err, strings.TrimSpace(stderr.String()))
			}
			return out, nil
		}
	}
	out, err := run(ctx, bin, j.args(p)...)
	if err != nil {
		return agentproto.JournalResult{}, err
	}
	return parseJournal(out, p.Limit), nil
}

// parseJournal converts journalctl's JSON lines into entries, oldest first.
func parseJournal(out []byte, limit int) agentproto.JournalResult {
	res := agentproto.JournalResult{Entries: []agentproto.JournalEntry{}}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var raw map[string]json.RawMessage
		if json.Unmarshal(sc.Bytes(), &raw) != nil {
			continue
		}
		e := agentproto.JournalEntry{
			Unit:    jsonString(raw["_SYSTEMD_UNIT"]),
			Ident:   jsonString(raw["SYSLOG_IDENTIFIER"]),
			Message: jsonMessage(raw["MESSAGE"]),
			Cursor:  jsonString(raw["__CURSOR"]),
		}
		if us, err := strconv.ParseInt(jsonString(raw["__REALTIME_TIMESTAMP"]), 10, 64); err == nil {
			e.Time = us / 1000
		}
		e.Priority, _ = strconv.Atoi(jsonString(raw["PRIORITY"]))
		if p := jsonString(raw["PRIORITY"]); p == "" {
			e.Priority = 6
		}
		if utf8.RuneCountInString(e.Message) > maxMessageLen {
			e.Message = string([]rune(e.Message)[:maxMessageLen]) + "…"
		}
		res.Entries = append(res.Entries, e)
	}
	if len(res.Entries) > limit {
		res.Entries = res.Entries[len(res.Entries)-limit:]
	}
	return res
}

func jsonString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

// jsonMessage handles MESSAGE as a string, or as a byte array when the
// message is not valid UTF-8.
func jsonMessage(raw json.RawMessage) string {
	if s := jsonString(raw); s != "" {
		return s
	}
	var b []byte
	var ints []int
	if json.Unmarshal(raw, &ints) == nil {
		for _, i := range ints {
			b = append(b, byte(i))
		}
		return strings.ToValidUTF8(string(b), "�")
	}
	return ""
}

func registerLogOps(s *Server, j *Journal, os *platform.Profile) {
	s.Register(Op{
		Name: agentproto.OpLogsUnits,
		Handle: Typed(func(context.Context, NoParams) (agentproto.LogUnitsResult, error) {
			return agentproto.LogUnitsResult{Units: LogUnits(os)}, nil
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpLogsJournal,
		Timeout: 30 * time.Second,
		Handle: Typed(func(ctx context.Context, p journalParams) (agentproto.JournalResult, error) {
			if p.Unit != "" && !slices.Contains(LogUnits(os), p.Unit) {
				return agentproto.JournalResult{}, &agentproto.Error{Code: agentproto.CodeForbidden, Message: fmt.Sprintf("the logs of %q are not available in the panel", p.Unit)}
			}
			return j.Read(ctx, p)
		}),
	})
}
