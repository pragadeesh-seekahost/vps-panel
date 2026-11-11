package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Fail2ban watches logs and bans addresses that keep failing to log in.
// The panel writes one jail file (read after Ubuntu's defaults, so its
// values win) and two filters. Bans use Fail2ban's default iptables/nftables
// action, separate from UFW's rules, so a ban never shows up as (or
// disturbs) a firewall rule.

const (
	f2bClient      = "/usr/bin/fail2ban-client"
	f2bJailFile    = "/etc/fail2ban/jail.d/zz-skpanel.local"
	f2bPanelFilter = "/etc/fail2ban/filter.d/skpanel.conf"
	f2bWPFilter    = "/etc/fail2ban/filter.d/skpanel-wordpress.conf"
	f2bSettings    = "/etc/skpanel/fail2ban.json"
	defaultAuthLog = "/var/log/skpanel/auth.log"
	nginxSiteLogs  = "/var/log/nginx/skp-*.access.log"
	f2bLog         = "/var/log/fail2ban.log"
)

// F2BJails are the jails the panel manages, in display order.
var F2BJails = []string{"sshd", "skpanel", "wordpress", "recidive"}

var f2bJailRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Fail2banPanelFilter matches the panel's sign-in failures (see auth.AuthLog).
const Fail2banPanelFilter = `# Managed by skpanel: failed sign-ins to the panel.
[Definition]
failregex = skpanel: authentication failure; rhost=<HOST>(?:\s|$)
ignoreregex =
`

// Fail2banWordPressFilter matches failed WordPress logins and XML-RPC calls
// in the panel's JSON access log format. A failed login answers 200 (the
// form again); a successful one redirects (302).
const Fail2banWordPressFilter = `# Managed by skpanel: WordPress login and XML-RPC abuse.
[Definition]
failregex = "ip":"<HOST>","host":"[^"]*","m":"POST","u":"/(?:[^"?]*/)?(?:wp-login\.php|xmlrpc\.php)(?:\?[^"]*)?","s":(?:200|401|403)\b
ignoreregex =
`

func defaultF2BSettings() agentproto.Fail2banSettings {
	return agentproto.Fail2banSettings{
		BanTime: 3600, FindTime: 600, MaxRetry: 5, IgnoreIP: []string{},
		Jails: map[string]bool{"sshd": true, "skpanel": true, "wordpress": true, "recidive": true},
	}
}

func (s *SecurityOps) fail2banSettings() agentproto.Fail2banSettings {
	st := defaultF2BSettings()
	b, err := os.ReadFile(s.Stack.path(f2bSettings))
	if err != nil {
		return st
	}
	var saved agentproto.Fail2banSettings
	if json.Unmarshal(b, &saved) != nil || validF2BSettings(saved) != nil {
		return st
	}
	if saved.IgnoreIP == nil {
		saved.IgnoreIP = []string{}
	}
	for _, j := range F2BJails {
		if _, ok := saved.Jails[j]; !ok {
			saved.Jails[j] = true
		}
	}
	return saved
}

func validF2BSettings(st agentproto.Fail2banSettings) error {
	if st.BanTime < 60 || st.BanTime > 30*86400 {
		return errors.New("ban time must be between 1 minute and 30 days")
	}
	if st.FindTime < 60 || st.FindTime > 7*86400 {
		return errors.New("the counting window must be between 1 minute and 7 days")
	}
	if st.MaxRetry < 1 || st.MaxRetry > 100 {
		return errors.New("attempts before a ban must be between 1 and 100")
	}
	if len(st.IgnoreIP) > 50 {
		return errors.New("at most 50 addresses can be on the never-ban list")
	}
	for _, ip := range st.IgnoreIP {
		if _, err := netip.ParsePrefix(ip); err != nil {
			if _, err := netip.ParseAddr(ip); err != nil {
				return fmt.Errorf("%q is not an IP address or network", ip)
			}
		}
	}
	if st.Jails == nil {
		return errors.New("jails are missing")
	}
	for j := range st.Jails {
		if !slices.Contains(F2BJails, j) {
			return fmt.Errorf("unknown jail %q", j)
		}
	}
	return nil
}

type fail2banApplyParams agentproto.Fail2banSettings

func (p fail2banApplyParams) Validate() error {
	return validF2BSettings(agentproto.Fail2banSettings(p))
}

func (s *SecurityOps) authLog() string {
	if s.AuthLog != "" {
		return s.AuthLog
	}
	return defaultAuthLog
}

func (s *SecurityOps) f2bInstalled() bool {
	_, err := os.Stat(s.Stack.path(f2bClient))
	return err == nil
}

// JailEnv is what the jail file depends on besides the settings.
type JailEnv struct {
	SSHPort, PanelPort int
	PanelLog           string // the panel's sign-in failure log
	HavePanelLog       bool
	HaveSiteLogs       bool // at least one website access log exists
}

// RenderJails writes the panel's jail file. Jails whose logs do not exist
// yet stay off: Fail2ban refuses to start with a missing log.
func RenderJails(st agentproto.Fail2banSettings, env JailEnv) []byte {
	var b strings.Builder
	b.WriteString("# Managed by skpanel (Security > Fail2ban). Changes here are overwritten.\n")
	b.WriteString("[DEFAULT]\n")
	fmt.Fprintf(&b, "bantime = %d\nfindtime = %d\nmaxretry = %d\n", st.BanTime, st.FindTime, st.MaxRetry)
	b.WriteString("ignoreip = 127.0.0.1/8 ::1")
	for _, ip := range st.IgnoreIP {
		b.WriteString(" " + ip)
	}
	b.WriteString("\n")
	on := func(j string) bool { return st.Jails[j] }
	fmt.Fprintf(&b, "\n[sshd]\nenabled = %t\nbackend = systemd\nport = %d\n", on("sshd"), env.SSHPort)
	fmt.Fprintf(&b, "\n[skpanel]\nenabled = %t\nbackend = polling\nfilter = skpanel\nport = %d\nlogpath = %s\n", on("skpanel") && env.HavePanelLog, env.PanelPort, env.PanelLog)
	fmt.Fprintf(&b, "\n[wordpress]\nenabled = %t\nbackend = polling\nfilter = skpanel-wordpress\nport = http,https\nlogpath = %s\n", on("wordpress") && env.HaveSiteLogs, nginxSiteLogs)
	fmt.Fprintf(&b, "\n[recidive]\nenabled = %t\nbackend = polling\nlogpath = %s\nbantime = 604800\nfindtime = 86400\n", on("recidive"), f2bLog)
	return []byte(b.String())
}

// ensureLog creates an empty log file owned like its directory, so a jail
// can watch it before anything was written.
func (s *SecurityOps) ensureLog(path string) {
	p := s.Stack.path(path)
	if _, err := os.Stat(p); err == nil {
		return
	}
	fi, err := os.Stat(filepath.Dir(p))
	if err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		_ = f.Chown(int(st.Uid), int(st.Gid))
	}
	f.Close()
}

// Fail2banApply writes the configuration and (re)starts Fail2ban.
func (s *SecurityOps) Fail2banApply(ctx context.Context, st agentproto.Fail2banSettings) error {
	_, err := s.applyFail2ban(ctx, st)
	return err
}

// applyFail2ban writes the jails, reloading Fail2ban only when they changed
// and otherwise making sure it runs. It reports a change.
func (s *SecurityOps) applyFail2ban(ctx context.Context, st agentproto.Fail2banSettings) (bool, error) {
	if !s.f2bInstalled() {
		return false, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "Fail2ban is not installed"}
	}
	// The owner's save, an SSH port change and a new site's refresh can come
	// at once; each writes the whole configuration.
	s.f2bMu.Lock()
	defer s.f2bMu.Unlock()
	authLog := s.authLog()
	s.ensureLog(authLog)
	s.ensureLog(f2bLog)
	logs, _ := filepath.Glob(s.Stack.path(nginxSiteLogs))
	_, err := os.Stat(s.Stack.path(authLog))
	env := JailEnv{SSHPort: s.sshPort(ctx), PanelPort: s.PanelPort, PanelLog: authLog, HavePanelLog: err == nil, HaveSiteLogs: len(logs) > 0}
	txn := &fileTxn{root: s.Stack.Root}
	changed := false
	for _, f := range []struct {
		path string
		data []byte
	}{
		{f2bPanelFilter, []byte(Fail2banPanelFilter)},
		{f2bWPFilter, []byte(Fail2banWordPressFilter)},
		{f2bJailFile, RenderJails(st, env)},
	} {
		c, err := txn.Write(f.path, f.data, 0o644)
		if err != nil {
			_ = txn.Rollback()
			return false, err
		}
		changed = changed || c
	}
	if out, err := s.Stack.run(ctx, "fail2ban-client", "--test"); err != nil {
		_ = txn.Rollback()
		return false, &agentproto.Error{Code: agentproto.CodeInternal, Message: "Fail2ban rejected the configuration, so nothing was changed: " + tail(out, 800, err)}
	}
	// Saved with the jails, so a later refresh renders what runs.
	b, _ := json.Marshal(st)
	if _, err := txn.Write(f2bSettings, b, 0o640); err != nil {
		_ = txn.Rollback()
		return false, err
	}
	unit := s.Stack.OS.Services.Fail2ban + ".service"
	if _, err := s.Stack.run(ctx, "systemctl", "is-active", "--quiet", unit); err == nil {
		if !changed {
			return false, nil
		}
		if out, err := s.Stack.run(ctx, "fail2ban-client", "reload"); err != nil {
			return true, cmdError("reloading Fail2ban", out, err)
		}
		return true, nil
	}
	if out, err := s.Stack.run(ctx, "systemctl", "enable", "--now", unit); err != nil {
		return changed, cmdError("starting Fail2ban", out, err)
	}
	return true, nil
}

// refreshFail2ban re-renders the jails (after the SSH port changed or the
// first website appeared) when the panel manages Fail2ban.
func (s *SecurityOps) refreshFail2ban(ctx context.Context) {
	if _, err := os.Stat(s.Stack.path(f2bJailFile)); err != nil || !s.f2bInstalled() {
		return
	}
	if err := s.Fail2banApply(ctx, s.fail2banSettings()); err != nil && s.Log != nil {
		s.Log.Warn("updating Fail2ban", "err", err)
	}
}

// Fail2banStatus reports the jails and their bans.
func (s *SecurityOps) Fail2banStatus(ctx context.Context) agentproto.Fail2banStatus {
	st := agentproto.Fail2banStatus{Jails: []agentproto.Fail2banJail{}, Settings: s.fail2banSettings()}
	st.Installed = s.f2bInstalled()
	if !st.Installed {
		return st
	}
	_, err := os.Stat(s.Stack.path(f2bJailFile))
	st.Configured = err == nil
	_, err = s.Stack.run(ctx, "systemctl", "is-active", "--quiet", s.Stack.OS.Services.Fail2ban+".service")
	st.Running = err == nil
	running := map[string]bool{}
	if st.Running {
		if out, err := s.Stack.run(ctx, "fail2ban-client", "status"); err == nil {
			for _, j := range parseF2BList(string(out), "Jail list") {
				running[j] = true
			}
		}
	}
	names := slices.Clone(F2BJails)
	for j := range running {
		if !slices.Contains(names, j) {
			names = append(names, j)
		}
	}
	for _, name := range names {
		j := agentproto.Fail2banJail{Name: name, Enabled: st.Settings.Jails[name], Running: running[name], Banned: []string{}}
		if j.Running {
			if out, err := s.Stack.run(ctx, "fail2ban-client", "status", name); err == nil {
				parseF2BJail(string(out), &j)
			}
		}
		st.Jails = append(st.Jails, j)
	}
	return st
}

// f2bField returns the value after "key:" in fail2ban-client's tree output.
func f2bField(out, key string) (string, bool) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, key+":"); i >= 0 {
			return strings.TrimSpace(line[i+len(key)+1:]), true
		}
	}
	return "", false
}

func parseF2BList(out, key string) []string {
	v, ok := f2bField(out, key)
	if !ok || v == "" {
		return nil
	}
	res := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	return res
}

func parseF2BJail(out string, j *agentproto.Fail2banJail) {
	num := func(key string) int {
		v, _ := f2bField(out, key)
		n, _ := strconv.Atoi(v)
		return n
	}
	j.CurrentlyFailed = num("Currently failed")
	j.TotalFailed = num("Total failed")
	j.CurrentlyBanned = num("Currently banned")
	j.TotalBanned = num("Total banned")
	if ips := parseF2BList(out, "Banned IP list"); ips != nil {
		j.Banned = ips
	}
}

type fail2banUnbanParams agentproto.Fail2banUnbanParams

func (p fail2banUnbanParams) Validate() error {
	if !f2bJailRe.MatchString(p.Jail) {
		return errors.New("invalid jail")
	}
	if _, err := netip.ParseAddr(p.IP); err != nil {
		return errors.New("invalid IP address")
	}
	return nil
}

func registerFail2banOps(s *Server, sec *SecurityOps) {
	s.Register(Op{Name: agentproto.OpFail2banStatus, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.Fail2banStatus, error) {
		return sec.Fail2banStatus(ctx), nil
	})})
	s.Register(Op{Name: agentproto.OpFail2banApply, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p fail2banApplyParams) (struct{}, error) {
		return struct{}{}, sec.Fail2banApply(ctx, agentproto.Fail2banSettings(p))
	})})
	s.Register(Op{Name: agentproto.OpFail2banUnban, Handle: Typed(func(ctx context.Context, p fail2banUnbanParams) (struct{}, error) {
		out, err := sec.Stack.run(ctx, "fail2ban-client", "set", p.Jail, "unbanip", p.IP)
		if err != nil {
			return struct{}{}, cmdError("unbanning "+p.IP, out, err)
		}
		return struct{}{}, nil
	})})
}
