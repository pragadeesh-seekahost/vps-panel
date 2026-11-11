package agent

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

const journalOut = `{"__CURSOR":"s=abc;i=1","__REALTIME_TIMESTAMP":"1800000000000000","PRIORITY":"6","_SYSTEMD_UNIT":"ssh.service","SYSLOG_IDENTIFIER":"sshd","MESSAGE":"Accepted publickey for root"}
{"__CURSOR":"s=abc;i=2","__REALTIME_TIMESTAMP":"1800000001000000","PRIORITY":"3","_SYSTEMD_UNIT":"nginx.service","SYSLOG_IDENTIFIER":"nginx","MESSAGE":[104,105,255]}
not json
`

func journalClient(t *testing.T, run func(context.Context, string, ...string) ([]byte, error)) *agentclient.Client {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, _ := Listen(sock, -1)
	srv := NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)), self())
	RegisterDefaultOps(srv, Deps{OS: testOS, Services: &fakeSystemd{}, Journal: &Journal{Run: run}})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.Serve(ctx, ln)
	return agentclient.New(sock)
}

func TestJournalRead(t *testing.T) {
	var got []string
	c := journalClient(t, func(_ context.Context, name string, args ...string) ([]byte, error) {
		got = append([]string{name}, args...)
		return []byte(journalOut), nil
	})
	var res agentproto.JournalResult
	err := c.Call(context.Background(), agentproto.OpLogsJournal, agentproto.JournalParams{Unit: "ssh", Priority: 4, Since: "1h", Search: "Failed (pass)", Limit: 50}, &res)
	if err != nil {
		t.Fatal(err)
	}
	cmd := strings.Join(got, " ")
	for _, want := range []string{"journalctl", "--output=json", "--priority=0..4", "--unit=ssh.service", "--since=-1h", `--grep=failed \(pass\)`, "--lines=50"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("command %q lacks %q", cmd, want)
		}
	}
	if len(res.Entries) != 2 || res.Entries[0].Message != "Accepted publickey for root" || res.Entries[0].Time != 1800000000000 {
		t.Fatalf("entries %+v", res.Entries)
	}
	if res.Entries[1].Priority != 3 || res.Entries[1].Message != "hi�" {
		t.Fatalf("binary message entry %+v", res.Entries[1])
	}
}

func TestJournalValidation(t *testing.T) {
	c := journalClient(t, func(context.Context, string, ...string) ([]byte, error) { return nil, nil })
	for name, p := range map[string]agentproto.JournalParams{
		"unmanaged unit": {Unit: "postgresql", Priority: 6, Limit: 10},
		"bad priority":   {Priority: 9, Limit: 10},
		"bad since":      {Since: "1y", Priority: 6, Limit: 10},
		"huge limit":     {Priority: 6, Limit: 100000},
		"bad cursor":     {Priority: 6, Limit: 10, AfterCursor: "x; rm -rf /"},
		"long search":    {Priority: 6, Limit: 10, Search: strings.Repeat("a", 200)},
	} {
		err := c.Call(context.Background(), agentproto.OpLogsJournal, p, nil)
		if code := agentCode(t, err); code != agentproto.CodeInvalidParams && code != agentproto.CodeForbidden {
			t.Errorf("%s: code %s", name, code)
		}
	}
	if err := c.Call(context.Background(), agentproto.OpLogsJournal, agentproto.JournalParams{Unit: "skpanel", Priority: 7, Limit: 10}, nil); err != nil {
		t.Fatalf("panel unit refused: %v", err)
	}
}
