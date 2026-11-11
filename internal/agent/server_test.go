package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

type fakeSystemd struct {
	mu      sync.Mutex
	units   map[string]string // unit -> ActiveState
	actions []string
}

func (f *fakeSystemd) Status(_ context.Context, unit string) (agentproto.ServiceStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state, ok := f.units[unit]
	if !ok {
		return agentproto.ServiceStatus{Unit: unit, LoadState: "not-found"}, ErrUnitNotFound
	}
	return agentproto.ServiceStatus{Unit: unit, LoadState: "loaded", ActiveState: state}, nil
}

func (f *fakeSystemd) Action(_ context.Context, action, unit string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.units[unit]; !ok {
		return ErrUnitNotFound
	}
	f.actions = append(f.actions, action+" "+unit)
	if action == "stop" {
		f.units[unit] = "inactive"
	} else {
		f.units[unit] = "active"
	}
	return nil
}

// startAgent runs an agent on a temporary socket that admits allowedUIDs.
func startAgent(t *testing.T, sm ServiceManager, allowedUIDs ...uint32) *agentclient.Client {
	return startAgentWith(t, sm, &RootPassword{ShadowPath: "/nonexistent"}, allowedUIDs...)
}

func startAgentWith(t *testing.T, sm ServiceManager, rp *RootPassword, allowedUIDs ...uint32) *agentclient.Client {
	t.Helper()
	return startAgentOps(t, func(srv *Server) { RegisterDefaultOps(srv, Deps{OS: testOS, Services: sm, RootPassword: rp}) }, allowedUIDs...)
}

// startAgentOps runs an agent whose operations register adds.
func startAgentOps(t *testing.T, register func(*Server), allowedUIDs ...uint32) *agentclient.Client {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := Listen(sock, -1)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)), allowedUIDs...)
	register(srv)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return agentclient.New(sock)
}

func self() uint32 { return uint32(os.Getuid()) }

func agentCode(t *testing.T, err error) string {
	t.Helper()
	var ae *agentproto.Error
	if !errors.As(err, &ae) {
		t.Fatalf("want *agentproto.Error, got %v", err)
	}
	return ae.Code
}

func TestPing(t *testing.T) {
	c := startAgent(t, &fakeSystemd{}, self())
	var res agentproto.PingResult
	if err := c.Call(context.Background(), agentproto.OpPing, nil, &res); err != nil {
		t.Fatal(err)
	}
	if res.PID != os.Getpid() {
		t.Fatalf("pid = %d", res.PID)
	}
}

func TestRejectsUnauthorisedUID(t *testing.T) {
	c := startAgent(t, &fakeSystemd{}, self()+12345)
	err := c.Call(context.Background(), agentproto.OpPing, nil, nil)
	if code := agentCode(t, err); code != agentproto.CodeForbidden {
		t.Fatalf("code = %s", code)
	}
}

func TestUnknownOp(t *testing.T) {
	c := startAgent(t, &fakeSystemd{}, self())
	err := c.Call(context.Background(), "shell.exec", map[string]string{"cmd": "id"}, nil)
	if code := agentCode(t, err); code != agentproto.CodeUnknownOp {
		t.Fatalf("code = %s", code)
	}
}

func TestServiceListSkipsMissingUnits(t *testing.T) {
	sm := &fakeSystemd{units: map[string]string{"nginx": "active", "php8.3-fpm": "active", "ssh": "active"}}
	c := startAgent(t, sm, self())
	var res agentproto.ServiceListResult
	if err := c.Call(context.Background(), agentproto.OpServiceList, nil, &res); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range res.Services {
		got = append(got, s.Unit)
	}
	want := []string{"nginx", "php8.3-fpm", "ssh"}
	if len(got) != len(want) {
		t.Fatalf("units = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("units = %v, want %v", got, want)
		}
	}
}

func TestServiceActionValidation(t *testing.T) {
	sm := &fakeSystemd{units: map[string]string{"nginx": "active", "ssh": "active"}}
	c := startAgent(t, sm, self())
	ctx := context.Background()

	cases := []struct {
		name   string
		params any
		code   string
	}{
		{"unmanaged unit", agentproto.ServiceActionParams{Unit: "skpanel-agent", Action: "stop"}, agentproto.CodeForbidden},
		{"injection attempt", agentproto.ServiceActionParams{Unit: "nginx; rm -rf /", Action: "restart"}, agentproto.CodeInvalidParams},
		{"well-formed but not managed", agentproto.ServiceActionParams{Unit: "docker", Action: "stop"}, agentproto.CodeForbidden},
		{"bad action", agentproto.ServiceActionParams{Unit: "nginx", Action: "mask"}, agentproto.CodeInvalidParams},
		{"stop ssh", agentproto.ServiceActionParams{Unit: "ssh", Action: "stop"}, agentproto.CodeForbidden},
		{"unknown field", map[string]string{"unit": "nginx", "action": "restart", "extra": "x"}, agentproto.CodeInvalidParams},
		{"not installed", agentproto.ServiceActionParams{Unit: "mariadb", Action: "restart"}, agentproto.CodeNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := c.Call(ctx, agentproto.OpServiceAction, tc.params, nil)
			if code := agentCode(t, err); code != tc.code {
				t.Fatalf("code = %s, want %s", code, tc.code)
			}
		})
	}
	if len(sm.actions) != 0 {
		t.Fatalf("rejected requests reached systemd: %v", sm.actions)
	}

	var st agentproto.ServiceStatus
	if err := c.Call(ctx, agentproto.OpServiceAction, agentproto.ServiceActionParams{Unit: "nginx", Action: "stop"}, &st); err != nil {
		t.Fatal(err)
	}
	if st.ActiveState != "inactive" {
		t.Fatalf("state after stop = %q", st.ActiveState)
	}
	if err := c.Call(ctx, agentproto.OpServiceAction, agentproto.ServiceActionParams{Unit: "ssh", Action: "restart"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSocketMode(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := Listen(sock, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	st, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o660 {
		t.Fatalf("socket mode = %v, want 0660", st.Mode().Perm())
	}
}

func TestParseShow(t *testing.T) {
	out := []byte("Id=nginx.service\nDescription=A high performance web server\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\nMainPID=812\nActiveEnterTimestamp=Mon 2026-10-12 09:00:00 UTC\n")
	st := parseShow("nginx", out)
	if st.ActiveState != "active" || st.SubState != "running" || st.MainPID != 812 || st.UnitFileState != "enabled" || st.Description == "" {
		t.Fatalf("parsed %+v", st)
	}
}

func TestUpdateOps(t *testing.T) {
	dir := t.TempDir()
	var ran []string
	ops := &UpdateOps{
		PolicyFile: filepath.Join(dir, "update.json"), StateDir: dir, Self: "/opt/skpanel/current/skpanel", ConfigPath: "/etc/skpanel/config.toml",
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil, nil
		},
	}
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, _ := Listen(sock, -1)
	srv := NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)), self())
	RegisterDefaultOps(srv, Deps{OS: testOS, Services: &fakeSystemd{}, Update: ops})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.Serve(ctx, ln)
	c := agentclient.New(sock)

	var info agentproto.UpdateInfo
	if err := c.Call(ctx, agentproto.OpUpdateStatus, nil, &info); err != nil || !strings.Contains(string(info.Policy), `"stable"`) {
		t.Fatalf("status: %s %v", info.Policy, err)
	}
	if err := c.Call(ctx, agentproto.OpUpdateSetPolicy, agentproto.UpdatePolicy{Channel: "../etc"}, nil); agentCode(t, err) != agentproto.CodeInvalidParams {
		t.Fatal("bad channel accepted")
	}
	if err := c.Call(ctx, agentproto.OpUpdateSetPolicy, agentproto.UpdatePolicy{Auto: false, Channel: "beta", Window: "01:00-04:00"}, &info); err != nil || !strings.Contains(string(info.Policy), `"beta"`) {
		t.Fatalf("set policy: %s %v", info.Policy, err)
	}
	c.Call(ctx, agentproto.OpUpdateCheck, nil, nil)
	c.Call(ctx, agentproto.OpUpdateApply, nil, nil)
	want := []string{"/opt/skpanel/current/skpanel update check --config /etc/skpanel/config.toml", "systemctl start --no-block skpanel-update-now.service"}
	if strings.Join(ran, "|") != strings.Join(want, "|") {
		t.Fatalf("commands %q", ran)
	}
}

// On a system without a profile the agent still answers what needs none
// (pings, logs) and refuses the rest with the reason, so it never guesses
// at packages or paths.
func TestUnsupportedSystem(t *testing.T) {
	reason := &platform.UnsupportedError{OS: platform.OS{ID: "rocky", VersionID: "9.4", PrettyName: "Rocky Linux 9.4"}}
	c := startAgentOps(t, func(srv *Server) {
		RegisterDefaultOps(srv, Deps{OSError: reason, Services: &fakeSystemd{}, Stack: &WebStack{}, Security: &SecurityOps{}})
	}, self())
	ctx := context.Background()
	var ping agentproto.PingResult
	if err := c.Call(ctx, agentproto.OpPing, struct{}{}, &ping); err != nil {
		t.Fatalf("ping: %v", err)
	}
	var units agentproto.LogUnitsResult
	if err := c.Call(ctx, agentproto.OpLogsUnits, struct{}{}, &units); err != nil || len(units.Units) == 0 {
		t.Fatalf("log units: %v %v", units, err)
	}
	for _, op := range []string{agentproto.OpStackStatus, agentproto.OpServiceList, agentproto.OpSecurityAudit, agentproto.OpFirewallStatus} {
		err := c.Call(ctx, op, struct{}{}, nil)
		if agentCode(t, err) != agentproto.CodeUnsupported || !strings.Contains(err.Error(), "Rocky Linux 9.4") || !strings.Contains(err.Error(), "Ubuntu 24.04 LTS") {
			t.Errorf("%s: %v", op, err)
		}
	}
}
