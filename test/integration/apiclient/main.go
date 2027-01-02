// Command apiclient drives a real panel over HTTPS for the integration tests.
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

const (
	email    = "owner@ci.example.com"
	password = "integration-test-owner-pass-42"
)

type state struct {
	Base       string `json:"base"`
	Cookie     string `json:"cookie"`
	CSRF       string `json:"csrf"`
	TOTPSecret string `json:"totp_secret"`
	LastStep   int64  `json:"last_step"`
}

type client struct {
	st   *state
	path string
	http *http.Client
}

func (c *client) save() error {
	b, _ := json.MarshalIndent(c.st, "", "  ")
	return os.WriteFile(c.path, b, 0o600)
}

func (c *client) do(method, path string, body any, out any) (int, error) {
	code, raw, err := c.send(method, path, body, out)
	for wait := 0; code == http.StatusConflict && bytes.Contains(raw, []byte(`"code":"busy"`)) && wait < 60; wait++ {
		time.Sleep(2 * time.Second)
		code, raw, err = c.send(method, path, body, out)
	}
	if code == http.StatusForbidden && bytes.Contains(raw, []byte(`"confirm_required"`)) {
		if cc, _, cerr := c.send("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil); cerr == nil && cc == http.StatusOK {
			code, _, err = c.send(method, path, body, out)
		}
	}
	return code, err
}

func (c *client) send(method, path string, body any, out any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.st.Base+path, rd)
	req.Header.Set("Origin", c.st.Base)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.st.Cookie != "" {
		req.Header.Set("Cookie", "__Host-skp_session="+c.st.Cookie)
	}
	if c.st.CSRF != "" && method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", c.st.CSRF)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	for _, ck := range resp.Cookies() {
		if ck.Name == "__Host-skp_session" {
			c.st.Cookie = ck.Value
		}
	}
	raw, _ := io.ReadAll(resp.Body)
	var csrf struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(raw, &csrf) == nil && csrf.CSRF != "" {
		c.st.CSRF = csrf.CSRF
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, raw, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, raw)
		}
	}
	if resp.StatusCode >= 300 && out == nil {
		return resp.StatusCode, raw, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, raw)
	}
	return resp.StatusCode, raw, nil
}

// nextCode returns a code the panel has not taken yet. The panel takes codes at most one step
// ahead of its clock, so a step further ahead is waited for, as a person waits for a new code.
func (c *client) nextCode() string {
	step := max(auth.TOTPStep(time.Now()), c.st.LastStep+1)
	for auth.TOTPStep(time.Now())+1 < step {
		time.Sleep(time.Second)
	}
	c.st.LastStep = step
	code, _ := auth.TOTPCode(c.st.TOTPSecret, step)
	return code
}

func expect(cond bool, format string, args ...any) {
	if !cond {
		fmt.Fprintf(os.Stderr, "FAIL: "+format+"\n", args...)
		os.Exit(1)
	}
}

type options struct {
	rootPW      string
	wantVersion string
	unit        string
	action      string
	autoUpd     bool
	channel     string
	claimCode   string
	domain      string
	aliases     string
	keyPath     string
	ip          string
	sftpUser    string
	out         string
	mailDir     string
	mailBusy    string
	minutes     int
	pkg         string
	question    string
	answer      string
	wantErr     string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: apiclient <command> --state FILE ...")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	stateFile := fs.String("state", "/tmp/skpanel-it-state.json", "session state file")
	base := fs.String("base", "https://127.0.0.1:8443", "panel URL")
	var o options
	fs.StringVar(&o.rootPW, "root-password", "", "root password for the claim")
	fs.StringVar(&o.wantVersion, "want-version", "", "expected panel version")
	fs.StringVar(&o.unit, "unit", "cron", "service")
	fs.StringVar(&o.action, "action", "restart", "service action")
	fs.BoolVar(&o.autoUpd, "auto", true, "auto-update policy")
	fs.StringVar(&o.channel, "channel", "stable", "update channel")
	fs.StringVar(&o.claimCode, "code", "", "claim code (instead of the root password)")
	fs.StringVar(&o.domain, "domain", "", "site domain")
	fs.StringVar(&o.aliases, "aliases", "", "comma-separated extra domains")
	fs.StringVar(&o.keyPath, "key", "/tmp/skpanel-it-key", "where to write the SSH private key")
	fs.StringVar(&o.ip, "ip", "", "IP address (fail2ban-unban)")
	fs.StringVar(&o.sftpUser, "sftp-user", "skpbackup", "SFTP account for remote backups")
	fs.StringVar(&o.out, "out", "", "where to write the browser test's sessions")
	fs.StringVar(&o.mailDir, "mail-dir", "", "where the test email service writes what it receives")
	fs.StringVar(&o.mailBusy, "mail-busy", "", "the file that keeps the test email service asking later… addresses to try again")
	fs.StringVar(&o.pkg, "package", "", "the package an update stops at")
	fs.StringVar(&o.question, "question", "", "text of the question the update terminal shows")
	fs.StringVar(&o.answer, "answer", "", "what to type for it")
	fs.StringVar(&o.wantErr, "error", "", "text the refusal must contain")
	fs.IntVar(&o.minutes, "minutes", 300, "how long the soak test keeps the panel busy")
	fs.Parse(os.Args[2:])

	c := &client{st: &state{Base: *base}, path: *stateFile, http: &http.Client{
		Timeout:   3 * time.Minute,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}, //nolint:gosec // test against self-signed panel
	}}
	if raw, err := os.ReadFile(*stateFile); err == nil {
		json.Unmarshal(raw, c.st)
	}
	run, ok := commands(c, o)[os.Args[1]]
	if !ok {
		fmt.Fprintln(os.Stderr, "unknown command", os.Args[1])
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	if err := c.save(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func commands(c *client, o options) map[string]func() error {
	return map[string]func() error{
		"claim":               func() error { return claim(c, o.rootPW, o.claimCode) },
		"check":               func() error { return check(c, o.wantVersion) },
		"login":               func() error { return login(c) },
		"service":             func() error { return service(c, o.unit, o.action) },
		"monitoring":          func() error { return monitoring(c) },
		"stack-install":       func() error { return stackInstall(c) },
		"site-create":         func() error { return siteCreate(c, o.domain, o.aliases) },
		"site-update":         func() error { return siteUpdate(c, o.domain, o.aliases) },
		"site-ssl":            func() error { return siteSSL(c, o.domain) },
		"site-delete":         func() error { return siteDelete(c, o.domain) },
		"databases":           func() error { return databases(c, o.domain) },
		"cron":                func() error { return cronJobs(c, o.domain) },
		"files":               func() error { return files(c, o.domain) },
		"ssh":                 func() error { return sshAccess(c, o.domain, o.keyPath) },
		"roles":               func() error { return roles(c, o.domain) },
		"wordpress":           func() error { return wordpress(c, o.domain) },
		"security":            func() error { return security(c) },
		"fail2ban-unban":      func() error { return fail2banUnban(c, o.ip) },
		"malware":             func() error { return malware(c, o.domain) },
		"custom-cert":         func() error { return customCert(c, o.domain) },
		"php-settings":        func() error { return phpSettings(c, o.domain) },
		"phpmyadmin":          func() error { return phpMyAdmin(c, o.domain) },
		"load":                func() error { return loadTest(c, 30) },
		"apps":                func() error { return apps(c) },
		"apps-backup":         func() error { return appsBackup(c) },
		"postgres":            func() error { return postgres(c, o.domain) },
		"redirects":           func() error { return redirects(c, o.domain) },
		"stats":               func() error { return visitorStats(c, o.domain) },
		"usage":               func() error { return diskUsage(c, o.domain) },
		"staging":             func() error { return staging(c, o.domain) },
		"apps-final":          func() error { return appsFinal(c) },
		"no-space":            func() error { return noSpace(c, o.domain) },
		"space-ok":            func() error { return spaceOK(c, o.domain) },
		"repair":              func() error { return repair(c, o.domain) },
		"repair-after-update": func() error { return repairAfterUpdate(c, o.wantVersion) },
		"upgrade-check":       func() error { return upgradeCheck(c, o.domain) },
		"legacy-app":          func() error { return legacyApp(c) },
		"keep-plan":           func() error { return keepPlan(c, o.domain) },
		"plan-kept":           func() error { return planKept(c, o.domain) },
		"terminal":            func() error { return terminals(c, o.domain) },
		"backups":             func() error { return backups(c, o.domain) },
		"vm-setup":            func() error { return vmSetup(c, o.domain) },
		"vm-verify":           func() error { return vmVerify(c, o.domain) },
		"crash":               func() error { return crash(c, o.domain) },
		"remote-backups":      func() error { return remoteBackups(c, o.domain, o.sftpUser) },
		"mail":                func() error { return siteMail(c, o.domain, o.mailDir, o.mailBusy) },
		"deploy":              func() error { return gitDeploy(c) },
		"deploy-final":        func() error { return deployFinal(c) },
		"mail-final":          func() error { return mailFinal(c, o.domain) },
		"soak":                func() error { return soak(c, o.minutes, o.out) },
		"policy":              func() error { return policy(c, o.autoUpd, o.channel) },
		"browser-accounts":    func() error { return browserAccounts(c, o.domain, o.out) },
		"php-matrix":          func() error { return phpMatrix(c, o.domain) },
		"more-routes":         func() error { return moreRoutes(c, o.domain) },
		"frameworks":          func() error { return frameworks(c) },
		"frameworks-delete":   func() error { return deleteFrameworkSites(c) },
		"os-updates":          func() error { return osUpdates(c) },
		"os-updates-stuck":    func() error { return osUpdatesStuck(c, o.pkg) },
		"update-terminal":     func() error { return updateTerminal(c, o.question, o.answer) },
		"os-updates-refused":  func() error { return osUpdatesRefused(c, o.wantErr) },
	}
}

func policy(c *client, auto bool, channel string) error {
	var info map[string]any
	code, err := c.do("PUT", "/api/v1/updates/policy", map[string]any{"auto": auto, "channel": channel, "window": "", "pin": ""}, &info)
	expect(err == nil && code == 200, "set policy: %d %v", code, err)
	fmt.Println("ok: update policy auto =", auto, "channel =", channel)
	return nil
}

func claim(c *client, rootPW, claimCode string) error {
	var st struct {
		Claimed           bool `json:"claimed"`
		RootPasswordClaim bool `json:"root_password_claim"`
	}
	if _, err := c.do("GET", "/api/v1/status", nil, &st); err != nil {
		return err
	}
	expect(!st.Claimed, "fresh install reports claimed")
	if claimCode == "" {
		expect(st.RootPasswordClaim, "root-password claim not offered although root has a password")
	}

	var e struct{ Error struct{ Code string } }
	code, _ := c.do("POST", "/api/v1/claim/start", map[string]string{"code": "aaaa-bbbb-cccc-dddd"}, &e)
	expect(code == 401, "wrong claim code: got %d", code)
	if claimCode == "" {
		code, _ = c.do("POST", "/api/v1/claim/start", map[string]string{"root_password": "not-the-root-password"}, &e)
		expect(code == 401, "wrong root password: got %d", code)
	}

	var start auth.ClaimStart
	proof := map[string]string{"root_password": rootPW}
	if claimCode != "" {
		proof = map[string]string{"code": claimCode}
	}
	code, err := c.do("POST", "/api/v1/claim/start", proof, &start)
	expect(err == nil && code == 200 && start.Ticket != "", "claim with root password: %d %v", code, err)
	c.st.TOTPSecret = start.TOTPSecret

	var done struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	code, err = c.do("POST", "/api/v1/claim/complete", map[string]string{"ticket": start.Ticket, "email": email, "password": password, "code": c.nextCode()}, &done)
	expect(err == nil && code == 200 && len(done.RecoveryCodes) == 10 && c.st.Cookie != "", "claim complete: %d %v", code, err)
	fmt.Println("ok: claimed with the root password; two-step login enrolled")
	return nil
}

func check(c *client, want string) error {
	var me struct {
		User struct{ Email string } `json:"user"`
	}
	code, err := c.do("GET", "/api/v1/auth/me", nil, &me)
	expect(err == nil && code == 200 && me.User.Email == email, "session lost: %d %v", code, err)
	var info struct {
		PanelVersion string `json:"panel_version"`
	}
	code, err = c.do("GET", "/api/v1/system/info", nil, &info)
	expect(err == nil && code == 200, "system info: %d %v", code, err)
	if want != "" {
		expect(info.PanelVersion == want, "panel version %s, want %s", info.PanelVersion, want)
	}
	var v struct {
		OK      bool `json:"ok"`
		Entries int  `json:"entries"`
	}
	code, err = c.do("GET", "/api/v1/audit/verify", nil, &v)
	expect(err == nil && code == 200 && v.OK && v.Entries > 0, "audit chain: %+v %v", v, err)
	fmt.Printf("ok: session valid, version %s, audit chain intact (%d entries)\n", info.PanelVersion, v.Entries)
	return nil
}

func login(c *client) error {
	c.st.Cookie, c.st.CSRF = "", ""
	var lr struct {
		MFA       bool   `json:"mfa_required"`
		Challenge string `json:"challenge"`
	}
	code, err := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}, &lr)
	expect(err == nil && code == 200 && lr.MFA, "login: %d %v", code, err)
	var out map[string]any
	code, err = c.do("POST", "/api/v1/auth/mfa", map[string]string{"challenge": lr.Challenge, "code": c.nextCode()}, &out)
	expect(err == nil && code == 200 && c.st.Cookie != "", "two-step login: %d %v %v", code, err, out)
	fmt.Println("ok: fresh sign-in with password and two-step code")
	return nil
}

func service(c *client, unit, action string) error {
	var list struct {
		Services []struct {
			Unit        string `json:"unit"`
			ActiveState string `json:"active_state"`
		} `json:"services"`
	}
	code, err := c.do("GET", "/api/v1/services", nil, &list)
	expect(err == nil && code == 200, "services: %d %v", code, err)
	found := false
	for _, s := range list.Services {
		found = found || s.Unit == unit
	}
	expect(found, "%s not in service list %+v", unit, list.Services)
	var st struct {
		ActiveState string `json:"active_state"`
	}
	code, err = c.do("POST", "/api/v1/services/"+unit+"/"+action, nil, &st)
	expect(err == nil && code == 200 && st.ActiveState == "active", "%s %s: %d %+v %v", action, unit, code, st, err)

	var e map[string]any
	code, _ = c.do("POST", "/api/v1/services/ssh/stop", nil, &e)
	expect(code == 403, "stopping ssh was not refused: %d", code)
	var audit struct {
		Entries []struct{ Action, Target string } `json:"entries"`
	}
	c.do("GET", "/api/v1/audit?limit=5", nil, &audit)
	expect(len(audit.Entries) > 0 && strings.HasPrefix(audit.Entries[0].Action, "service."), "service action not audited: %+v", audit.Entries)
	fmt.Printf("ok: %s %s through the agent; ssh stop refused; audited\n", action, unit)
	return nil
}

func monitoring(c *client) error {
	var m struct {
		Step   int64                            `json:"step"`
		Series map[string][]struct{ V float64 } `json:"series"`
	}
	var code int
	var err error
	for i := 0; i < 12; i++ {
		code, err = c.do("GET", "/api/v1/metrics?range=1h&series=mem.used_pct,cpu.used_pct,fs.used_pct:*", nil, &m)
		expect(err == nil && code == 200, "metrics: %d %v", code, err)
		if len(m.Series["mem.used_pct"]) > 0 && len(m.Series["cpu.used_pct"]) > 0 {
			break
		}
		time.Sleep(5 * time.Second)
	}
	expect(len(m.Series["mem.used_pct"]) > 0 && m.Series["mem.used_pct"][0].V > 0, "no stored memory points: %+v", m.Series)
	expect(len(m.Series["cpu.used_pct"]) > 0, "no stored CPU points")
	expect(len(m.Series["fs.used_pct:/"]) > 0, "no root filesystem series: %v", keys(m.Series))

	var logs struct {
		Entries []struct{ Message, Unit string } `json:"entries"`
	}
	code, err = c.do("GET", "/api/v1/logs?source=skpanel&priority=7&since=1h&limit=50", nil, &logs)
	expect(err == nil && code == 200 && len(logs.Entries) > 0, "panel journal logs: %d %v (%d entries)", code, err, len(logs.Entries))
	code, err = c.do("GET", "/api/v1/logs?source=&priority=6&since=1h&search=skpanel&limit=20", nil, &logs)
	expect(err == nil && code == 200 && len(logs.Entries) > 0, "journal search: %d %v", code, err)

	var rules struct {
		Rules []struct{ Name string } `json:"rules"`
	}
	code, err = c.do("GET", "/api/v1/alerts/rules", nil, &rules)
	expect(err == nil && code == 200 && len(rules.Rules) == 7, "alert rules: %d %v %d", code, err, len(rules.Rules))
	var summary struct {
		Active []struct{ Rule string } `json:"active"`
	}
	code, err = c.do("GET", "/api/v1/alerts", nil, &summary)
	expect(err == nil && code == 200, "alerts summary: %d %v", code, err)
	fmt.Printf("ok: %d memory points stored, %d journal lines read, %d alert rules, %d active alerts\n",
		len(m.Series["mem.used_pct"]), len(logs.Entries), len(rules.Rules), len(summary.Active))
	return nil
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
