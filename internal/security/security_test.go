package security

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

func goodAudit() agentproto.SecurityAudit {
	return agentproto.SecurityAudit{
		FirewallInstalled: true, FirewallActive: true, Fail2banInstalled: true, Fail2banRunning: true,
		ClamAVInstalled: true, ClamAVSignatures: true, AutoUpdates: true,
		SSH: agentproto.SSHDStatus{Installed: true, Port: 22, PermitRootLogin: "prohibit-password", RootKeys: []agentproto.SSHKey{{Type: "ssh-ed25519"}}},
		Listening: []agentproto.ListeningPort{
			{Proto: "tcp", Address: "0.0.0.0", Port: 22, Public: true},
			{Proto: "tcp", Address: "0.0.0.0", Port: 443, Public: true},
			{Proto: "tcp", Address: "127.0.0.1", Port: 3306},
			{Proto: "tcp", Address: "::", Port: 8443, Public: true},
		},
	}
}

func check(t *testing.T, cs []Check, id string) Check {
	t.Helper()
	i := slices.IndexFunc(cs, func(c Check) bool { return c.ID == id })
	if i < 0 {
		t.Fatalf("no check %q", id)
	}
	return cs[i]
}

func TestEvaluate(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	site := sites.Site{Display: "shop.example", Kind: "php", PHP: "8.3", SSLState: "active", SSLExpires: now.Add(60 * 24 * time.Hour)}
	mal := MalwareSummary{LastScan: now.Add(-24 * time.Hour)}

	cs := Evaluate(goodAudit(), []sites.Site{site}, mal, 8443, now)
	for _, c := range cs {
		if c.Status != Pass {
			t.Errorf("%s: %s (%s)", c.ID, c.Status, c.Detail)
		}
	}
	if got := Score(cs); got != 100 {
		t.Fatalf("score %d", got)
	}

	a := agentproto.SecurityAudit{
		SSH:            agentproto.SSHDStatus{Installed: true, Port: 22, PermitRootLogin: "yes", PasswordAuth: true},
		PendingUpdates: 12, SecurityUpdates: 3, RebootRequired: true, UnfinishedUpdates: []string{"grub-pc"},
		Listening: []agentproto.ListeningPort{
			{Proto: "tcp", Address: "0.0.0.0", Port: 3306, Public: true, Process: "mariadbd"},
			{Proto: "tcp", Address: "0.0.0.0", Port: 6379, Public: true, Process: "redis-server"},
			{Proto: "udp", Address: "0.0.0.0", Port: 68, Public: true},
		},
		WorldWritable: []string{"/home/s_shop/public/wp-config.php"},
	}
	old := site
	old.PHP = "8.1"
	old.SSLExpires = now.Add(5 * 24 * time.Hour)
	cs = Evaluate(a, []sites.Site{old}, MalwareSummary{}, 8443, now)
	want := map[string]struct{ status, fix string }{
		"firewall":         {Fail, "install_ufw"},
		"fail2ban":         {Fail, "install_fail2ban"},
		"ssh_root":         {Fail, ""},
		"ssh_password":     {Warn, ""},
		"auto_updates":     {Fail, "auto_updates_on"},
		"pending_updates":  {Fail, "install_updates"},
		"updates_finished": {Fail, ""},
		"reboot":           {Warn, ""},
		"mariadb_public":   {Fail, ""},
		"open_ports":       {Warn, ""},
		"certificates":     {Fail, ""},
		"php_versions":     {Fail, ""},
		"world_writable":   {Fail, ""},
		"malware":          {Fail, "install_clamav"},
	}
	for id, w := range want {
		c := check(t, cs, id)
		if c.Status != w.status || c.Fix != w.fix {
			t.Errorf("%s: got %s/%q, want %s/%q (%s)", id, c.Status, c.Fix, w.status, w.fix, c.Detail)
		}
	}
	if u := check(t, cs, "updates_finished"); !strings.Contains(u.Detail, "(grub-pc)") || u.Link != "/security/updates" || u.FixLabel != "Finish in terminal" {
		t.Errorf("stuck update: %+v", u)
	}
	if p := check(t, cs, "open_ports"); !strings.Contains(p.Detail, "tcp/6379 (redis-server)") || strings.Contains(p.Detail, "/68") {
		t.Errorf("open ports: %s", p.Detail)
	}
	if s := Score(cs); s > 20 {
		t.Errorf("score of an unprotected server: %d", s)
	}

	a.SSH.RootKeys = append(a.SSH.RootKeys, agentproto.SSHKey{Type: "ssh-rsa", Bits: 4096})
	cs = Evaluate(a, nil, MalwareSummary{}, 8443, now)
	if c := check(t, cs, "ssh_root"); c.Fix != "ssh_root_keys" {
		t.Errorf("ssh_root fix: %+v", c)
	}
	if c := check(t, cs, "certificates"); c.Status != NA {
		t.Errorf("no sites: certificates %s", c.Status)
	}
	if c := check(t, cs, "malware"); c.Fix != "install_clamav" {
		t.Errorf("malware: %+v", c)
	}
	b := goodAudit()
	cs = Evaluate(b, []sites.Site{site}, MalwareSummary{LastScan: now.Add(-10 * 24 * time.Hour)}, 8443, now)
	if c := check(t, cs, "malware"); c.Status != Warn || c.Fix != "malware_scan" {
		t.Errorf("stale scan: %+v", c)
	}
	cs = Evaluate(b, []sites.Site{site}, MalwareSummary{Open: 2, LastScan: now}, 8443, now)
	if c := check(t, cs, "malware"); c.Status != Fail {
		t.Errorf("open findings: %+v", c)
	}
}

type fakeAgent struct {
	mu       sync.Mutex
	findings []agentproto.MalwareFinding
	calls    []string
	upload   agentproto.MalwareCheckResult
	watch    []agentproto.MalwareWatchEvent
	acked    int64
	audit    agentproto.SecurityAudit
	down     bool
}

func (f *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(params)
	f.calls = append(f.calls, op+" "+string(b))
	if f.down {
		return agentclient.ErrUnavailable
	}
	set := func(v any) {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, result)
	}
	switch op {
	case agentproto.OpSecurityAudit:
		set(f.audit)
	case agentproto.OpMalwareScan:
		set(agentproto.MalwareScanResult{Scanned: 100, Findings: f.findings, OfficialSignatures: true})
	case agentproto.OpMalwareQuarantine:
		set(agentproto.MalwareQuarantineResult{ID: "00112233aabbccdd"})
	case agentproto.OpMalwareCheckFile:
		set(f.upload)
	case agentproto.OpMalwareWatch:
		set(agentproto.MalwareWatchStatus{Running: true, Sites: 1, Events: f.watch})
	case agentproto.OpMalwareWatchAck:
		f.acked = params.(agentproto.MalwareWatchAckParams).Seq
		f.watch = nil
	}
	return nil
}

func newTestService(t *testing.T) (*Service, *fakeAgent, *jobs.Runner, int64) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := jobs.NewRunner(db, log)
	ag := &fakeAgent{}
	res, err := db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, php_version, state, created_at) VALUES ('shop.example', 'shopexample', 's_shopexample', 'php', '8.3', 'active', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	ss := sites.New(sites.Config{DB: db, Agent: ag, Jobs: r, Log: log})
	return New(Config{DB: db, Agent: ag, Jobs: r, Sites: ss, Log: log}), ag, r, id
}

func TestScanFindingsLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, siteID := newTestService(t)
	scan := func() {
		t.Helper()
		j, err := svc.StartScan(ctx, 0, 0, "manual")
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if got, _ := r.Get(ctx, j.ID); got.State != jobs.StateSucceeded {
			t.Fatalf("scan job: %+v", got)
		}
	}
	ag.findings = []agentproto.MalwareFinding{
		{Path: "public/wp-content/uploads/x.php", Signature: "Skpanel.PHP.Backdoor.EvalPost"},
		{Path: "public/eicar.txt", Signature: "Skpanel.Test.EICAR"},
	}
	scan()
	sum, _ := svc.MalwareSummary(ctx)
	if sum.Open != 2 || sum.LastScan.IsZero() {
		t.Fatalf("summary %+v", sum)
	}
	fs, _ := svc.Findings(ctx)
	if len(fs) != 2 || fs[0].Status != "open" {
		t.Fatalf("findings %+v", fs)
	}
	byPath := func(p string) Finding {
		fs, _ := svc.Findings(ctx)
		for _, f := range fs {
			if f.Path == p {
				return f
			}
		}
		t.Fatalf("no finding %s", p)
		return Finding{}
	}
	x := byPath("public/wp-content/uploads/x.php")
	eicar := byPath("public/eicar.txt")

	if _, err := svc.Act(ctx, x.ID, "restore"); err == nil {
		t.Fatal("restored a file that was never quarantined")
	}
	if f, err := svc.Act(ctx, x.ID, "quarantine"); err != nil || f.Status != "quarantined" || !f.Quarantined {
		t.Fatalf("quarantine: %+v %v", f, err)
	}
	if f, err := svc.Act(ctx, eicar.ID, "ignore"); err != nil || f.Status != "ignored" {
		t.Fatalf("ignore: %+v %v", f, err)
	}

	ag.findings = ag.findings[1:]
	scan()
	if sum, _ := svc.MalwareSummary(ctx); sum.Open != 0 {
		t.Fatalf("open after decisions: %+v", sum)
	}
	if f := byPath("public/eicar.txt"); f.Status != "ignored" {
		t.Fatalf("ignored finding: %+v", f)
	}
	if f, err := svc.Act(ctx, x.ID, "restore"); err != nil || f.Status != "restored" {
		t.Fatalf("restore: %+v %v", f, err)
	}
	ag.findings = append(ag.findings, agentproto.MalwareFinding{Path: "public/wp-content/uploads/x.php", Signature: "Skpanel.PHP.Backdoor.EvalPost"})
	scan()
	if f := byPath("public/wp-content/uploads/x.php"); f.Status != "open" {
		t.Fatalf("found again: %+v", f)
	}
	ag.findings = nil
	scan()
	if f := byPath("public/wp-content/uploads/x.php"); f.Status != "gone" {
		t.Fatalf("cleaned: %+v", f)
	}
	scans, _ := svc.Scans(ctx, 10)
	if len(scans) != 4 || scans[0].SiteID != siteID || scans[3].Found != 2 || scans[3].Scanned != 100 || !scans[0].Official {
		t.Fatalf("scans %+v", scans)
	}
	if _, err := svc.Act(ctx, 9999, "ignore"); err != fault.ErrNotFound {
		t.Fatalf("missing finding: %v", err)
	}
}

func TestSchedule(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestService(t)
	s, err := svc.Schedule(ctx)
	if err != nil || !s.Enabled || s.Hour != 2 {
		t.Fatalf("default schedule %+v %v", s, err)
	}
	if err := svc.SetSchedule(ctx, Schedule{Enabled: true, Hour: 24}); err == nil {
		t.Fatal("hour 24 accepted")
	}
	if err := svc.SetSchedule(ctx, Schedule{Enabled: false, Hour: 1}); err != nil {
		t.Fatal(err)
	}
	if s, _ := svc.Schedule(ctx); s.Enabled || s.Hour != 1 {
		t.Fatalf("saved schedule %+v", s)
	}
}

func TestNightlyScanRunsOncePerNight(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, _ := newTestService(t)
	ag.audit.ClamAVInstalled = true
	if err := svc.SetSchedule(ctx, Schedule{Enabled: true, Hour: 3}); err != nil {
		t.Fatal(err)
	}
	scans := func() int {
		r.Wait()
		list, err := r.ListKind(ctx, "malware.scan", 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	tick := func(at time.Time) {
		t.Helper()
		svc.now = func() time.Time { return at }
		_ = svc.scheduleTick(ctx)
	}
	night := time.Date(2026, 12, 10, 3, 0, 0, 0, time.Local)

	tick(night.Add(-time.Minute))
	if n := scans(); n != 0 {
		t.Fatalf("scan before the hour: %d", n)
	}
	ag.down = true
	tick(night)
	ag.down = false
	if n := scans(); n != 0 {
		t.Fatalf("scan while the agent is down: %d", n)
	}
	tick(night.Add(time.Minute))
	if n := scans(); n != 1 {
		t.Fatalf("the scan missed after the agent came back a minute later: %d scans", n)
	}
	tick(night.Add(2 * time.Minute))
	tick(night.Add(59 * time.Minute))
	if n := scans(); n != 1 {
		t.Fatalf("scanned again the same night: %d scans", n)
	}
	tick(night.Add(24 * time.Hour))
	if n := scans(); n != 2 {
		t.Fatalf("no scan the next night: %d scans", n)
	}
	if err := svc.SetSchedule(ctx, Schedule{Enabled: false, Hour: 3}); err != nil {
		t.Fatal(err)
	}
	tick(night.Add(48 * time.Hour))
	ag.audit.ClamAVInstalled = false
	if err := svc.SetSchedule(ctx, Schedule{Enabled: true, Hour: 3}); err != nil {
		t.Fatal(err)
	}
	tick(night.Add(72 * time.Hour))
	if n := scans(); n != 2 {
		t.Fatalf("scanned while switched off or without ClamAV: %d scans", n)
	}
	ag.calls = nil
	tick(night.Add(72*time.Hour + time.Minute))
	if len(ag.calls) != 0 {
		t.Fatalf("checked again the same night without ClamAV: %v", ag.calls)
	}
	ag.audit.ClamAVInstalled = true
	if _, err := svc.db.ExecContext(ctx, `DELETE FROM sites`); err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return night.Add(96 * time.Hour) }
	if err := svc.scheduleTick(ctx); err != nil {
		t.Fatalf("a server without websites: %v", err)
	}
	ag.calls = nil
	tick(night.Add(96*time.Hour + time.Minute))
	if len(ag.calls) != 0 {
		t.Fatalf("checked again the same night with nothing to scan: %v", ag.calls)
	}
}

func TestRecoverMarksCutOffScansFailed(t *testing.T) {
	svc, _, _, id := newTestService(t)
	ctx := context.Background()
	if _, err := svc.db.ExecContext(ctx, `INSERT INTO malware_scans (site_id, site_domain, origin, state, started_at) VALUES (?, 'shop.example', 'manual', 'running', 1)`, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	var state, msg string
	if err := svc.db.QueryRowContext(ctx, `SELECT state, error FROM malware_scans`).Scan(&state, &msg); err != nil || state != "failed" || !strings.Contains(msg, "restarted") {
		t.Fatalf("scan after restart: %q %q %v", state, msg, err)
	}
}

func TestCheckUpload(t *testing.T) {
	ctx := context.Background()
	svc, ag, _, siteID := newTestService(t)
	site, err := svc.sites.Get(ctx, siteID)
	if err != nil {
		t.Fatal(err)
	}
	ag.upload = agentproto.MalwareCheckResult{Checked: true}
	if b, err := svc.CheckUpload(ctx, site, "public/clean.php"); err != nil || b != "" {
		t.Fatalf("clean upload: %+v %v", b, err)
	}
	ag.upload = agentproto.MalwareCheckResult{}
	if b, err := svc.CheckUpload(ctx, site, "public/unchecked.php"); err != nil || b != "" {
		t.Fatalf("no scanner: %+v %v", b, err)
	}
	if fs, _ := svc.Findings(ctx); len(fs) != 0 {
		t.Fatalf("findings for clean uploads: %+v", fs)
	}

	ag.upload = agentproto.MalwareCheckResult{Checked: true, Signature: "Skpanel.PHP.Backdoor.EvalPost", QuarantineID: "aabbccddeeff0011"}
	b, err := svc.CheckUpload(ctx, site, "public/shell.php")
	if err != nil || b != "Skpanel.PHP.Backdoor.EvalPost" {
		t.Fatalf("infected upload: %+v %v", b, err)
	}
	fs, _ := svc.Findings(ctx)
	if len(fs) != 1 || fs[0].Status != "quarantined" || fs[0].Source != "upload" || !fs[0].Quarantined || fs[0].Path != "public/shell.php" {
		t.Fatalf("blocked upload finding: %+v", fs)
	}
	if f, err := svc.Act(ctx, fs[0].ID, "purge"); err != nil || f.Status != "deleted" {
		t.Fatalf("purge: %+v %v", f, err)
	}
	if _, err := svc.CheckUpload(ctx, site, "public/shell.php"); err != nil {
		t.Fatal(err)
	}
	if fs, _ := svc.Findings(ctx); len(fs) != 1 || fs[0].Status != "quarantined" {
		t.Fatalf("uploaded again: %+v", fs)
	}
	ag.findings = nil
	if _, err := svc.recordFindings(ctx, site, nil); err != nil {
		t.Fatal(err)
	}
	if fs, _ := svc.Findings(ctx); len(fs) != 1 || fs[0].Status != "quarantined" {
		t.Fatalf("after a clean scan: %+v", fs)
	}
}

func TestCollectWatch(t *testing.T) {
	ctx := context.Background()
	svc, ag, _, _ := newTestService(t)
	at := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	ag.watch = []agentproto.MalwareWatchEvent{
		{Seq: 4, Slug: "shopexample", Path: "public/wp-content/uploads/x.php", Signature: "Skpanel.PHP.Backdoor.EvalPost", QuarantineID: "aabbccddeeff0011", At: at},
		{Seq: 5, Slug: "deletedsite", Path: "public/y.php", Signature: "Skpanel.PHP.Backdoor.EvalPost", QuarantineID: "1122334455667788", At: at},
	}
	if err := svc.collectWatch(ctx); err != nil {
		t.Fatal(err)
	}
	if ag.acked != 5 {
		t.Fatalf("acknowledged up to %d", ag.acked)
	}
	fs, _ := svc.Findings(ctx)
	if len(fs) != 1 || fs[0].Source != "watch" || fs[0].Status != "quarantined" || !fs[0].Quarantined || !fs[0].FirstSeen.Equal(at) {
		t.Fatalf("findings: %+v", fs)
	}
	if w := svc.Watch(ctx); !w.Running || w.Sites != 1 {
		t.Fatalf("watch status: %+v", w)
	}
	if _, err := svc.Act(ctx, fs[0].ID, "restore"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Act(ctx, fs[0].ID, "ignore"); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ag.calls, func(c string) bool { return strings.HasPrefix(c, agentproto.OpMalwareAllow+" ") }) {
		t.Fatalf("watcher not told about the ignored file: %v", ag.calls)
	}
}

// Ubuntu's own nightly updates must not stop at GRUB's question either, so the panel keeps the
// boot disk right on a schedule.
func TestBootDiskIsKeptRightOnASchedule(t *testing.T) {
	svc, ag, _, _ := newTestService(t)
	i := slices.IndexFunc(svc.Tasks(), func(task schedule.Task) bool { return strings.Contains(task.Name, "boot disk") })
	if i < 0 {
		t.Fatal("no boot disk task")
	}
	if err := svc.Tasks()[i].Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(ag.calls, agentproto.OpSecurityUpdates+` {"action":"prepare"}`) {
		t.Fatalf("calls %v", ag.calls)
	}
}
