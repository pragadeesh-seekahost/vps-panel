package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

// The firewall is UFW, Ubuntu's own. The panel never keeps a separate copy
// of the rules: it reads them from UFW ("ufw show added") and changes them
// with UFW commands, so rules added on the command line show up too.
//
// Two changes can cut the owner off: turning the firewall on and removing
// a rule that keeps SSH or the panel reachable. Those are applied together
// with a snapshot of UFW's files and undone automatically unless the panel
// confirms them within the confirm window (commit-confirm, as on routers).

const (
	ufwBin          = "/usr/sbin/ufw"
	fwPendingFile   = "firewall-pending.json"
	fwSnapshotDir   = "firewall-snapshot"
	defaultFWWindow = 60 * time.Second
)

// ufwFiles are what a snapshot saves: the rules, and whether UFW is on.
// ufwRuleFiles hold the rules; ufwFiles are everything a change snapshots.
var (
	ufwRuleFiles = []string{"/etc/ufw/user.rules", "/etc/ufw/user6.rules"}
	ufwFiles     = append(slices.Clone(ufwRuleFiles), "/etc/ufw/ufw.conf", "/etc/default/ufw")
)

var (
	fwCommentRe = regexp.MustCompile(`^[A-Za-z0-9 ._:/()+-]{0,60}$`)
	fwPortRe    = regexp.MustCompile(`^([0-9]{1,5})(?::([0-9]{1,5}))?$`)
)

type fwPending struct {
	ID       string `json:"id"`
	Summary  string `json:"summary"`
	Expires  int64  `json:"expires"`
	WasOn    bool   `json:"was_on"`
	Snapshot string `json:"snapshot"`
}

func (s *SecurityOps) window() time.Duration {
	if s.ConfirmWindow > 0 {
		return s.ConfirmWindow
	}
	return defaultFWWindow
}

func (s *SecurityOps) ufwInstalled() bool {
	_, err := os.Stat(s.Stack.path(ufwBin))
	return err == nil
}

func (s *SecurityOps) ufwActive(ctx context.Context) bool {
	out, err := s.Stack.run(ctx, "ufw", "status")
	return err == nil && bytes.HasPrefix(bytes.TrimSpace(out), []byte("Status: active"))
}

// ufwDefaults reads the default policies from /etc/default/ufw, which
// holds them whether or not the firewall is on.
func (s *SecurityOps) ufwDefaults() (in, out string) {
	in, out = "deny", "allow"
	b, err := os.ReadFile(s.Stack.path("/etc/default/ufw"))
	if err != nil {
		return
	}
	policy := func(v string) string {
		switch strings.Trim(strings.TrimSpace(v), `"`) {
		case "ACCEPT":
			return "allow"
		case "REJECT":
			return "reject"
		default:
			return "deny"
		}
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "DEFAULT_INPUT_POLICY":
			in = policy(v)
		case "DEFAULT_OUTPUT_POLICY":
			out = policy(v)
		}
	}
	return
}

// ufwRules lists the rules in UFW's command form.
func (s *SecurityOps) ufwRules(ctx context.Context) ([]string, error) {
	out, err := s.Stack.run(ctx, "ufw", "show", "added")
	if err != nil {
		return nil, cmdError("reading the firewall rules", out, err)
	}
	var rules []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if r, ok := strings.CutPrefix(line, "ufw "); ok {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// splitUFW splits a rule in UFW's command form into words; UFW quotes
// comments with single quotes.
func splitUFW(s string) []string {
	var words []string
	var cur strings.Builder
	inQuote, have := false, false
	for _, r := range s {
		switch {
		case r == '\'':
			inQuote, have = !inQuote, true
		case r == ' ' && !inQuote:
			if have {
				words = append(words, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	if have {
		words = append(words, cur.String())
	}
	return words
}

// parseUFWRule turns a rule in UFW's command form into fields. Forms the
// panel cannot describe (routing, interfaces, outgoing port filters) are
// shown as written and marked unsupported.
func parseUFWRule(id string) agentproto.FirewallRule {
	r := agentproto.FirewallRule{ID: id, Direction: "in", Proto: "any", From: "any", Supported: true}
	u := &ufwWords{w: splitUFW(id)}
	switch u.peek() {
	case "allow", "deny", "reject", "limit":
		r.Action = u.next()
	default:
		r.Supported = false
		return r
	}
	u.options(&r)
	u.simpleForm(&r)
	for u.more() {
		u.clause(&r)
	}
	if r.From == "0.0.0.0/0" || r.From == "::/0" {
		r.From = "any"
	}
	return r
}

type ufwWords struct {
	w []string
	i int
}

func (u *ufwWords) more() bool { return u.i < len(u.w) }

func (u *ufwWords) peek() string {
	if u.more() {
		return u.w[u.i]
	}
	return ""
}

func (u *ufwWords) next() string {
	v := u.peek()
	if u.more() {
		u.i++
	}
	return v
}

func (u *ufwWords) skip(n int) {
	for range n {
		u.next()
	}
}

// options reads what comes before the rule itself: direction, interface
// and logging.
func (u *ufwWords) options(r *agentproto.FirewallRule) {
	for {
		switch u.peek() {
		case "in", "out":
			r.Direction = u.next()
		case "on":
			u.skip(2)
			r.Supported = false
		case "log", "log-all":
			u.next()
		default:
			return
		}
	}
}

// simpleForm reads PORT[/PROTO] or an application profile.
func (u *ufwWords) simpleForm(r *agentproto.FirewallRule) {
	switch u.peek() {
	case "", "from", "to", "proto", "comment":
		return
	}
	v := u.next()
	port, proto, hasProto := strings.Cut(v, "/")
	if !fwPortRe.MatchString(port) && !strings.Contains(port, ",") {
		r.App = v
		return
	}
	r.Port = port
	if hasProto {
		r.Proto = proto
	}
}

func (u *ufwWords) clause(r *agentproto.FirewallRule) {
	switch u.next() {
	case "from":
		r.From = u.next()
		if u.peek() == "port" {
			u.skip(2)
			r.Supported = false // source ports
		}
		if u.peek() == "app" {
			u.skip(2)
			r.Supported = false
		}
	case "to":
		if u.next() != "any" {
			r.Supported = false // a specific local address
		}
		if u.peek() == "port" {
			u.next()
			r.Port = u.next()
		}
		if u.peek() == "app" {
			u.next()
			r.App = u.next()
		}
	case "proto":
		r.Proto = u.next()
	case "comment":
		r.Comment = u.next()
	default:
		r.Supported = false
	}
}

// openTo reports whether r lets anyone reach TCP port p.
func openTo(r agentproto.FirewallRule, p int) bool {
	if r.Direction != "in" || (r.Action != "allow" && r.Action != "limit") || r.From != "any" {
		return false
	}
	if r.Proto != "any" && r.Proto != "tcp" {
		return false
	}
	if r.App != "" {
		return strings.EqualFold(r.App, "OpenSSH") && p == 22
	}
	if r.Port == "" {
		return true
	}
	for _, part := range strings.Split(r.Port, ",") {
		m := fwPortRe.FindStringSubmatch(part)
		if m == nil {
			continue
		}
		lo, _ := strconv.Atoi(m[1])
		hi := lo
		if m[2] != "" {
			hi, _ = strconv.Atoi(m[2])
		}
		if p >= lo && p <= hi {
			return true
		}
	}
	return false
}

func (s *SecurityOps) sshPort(ctx context.Context) int {
	return s.Stack.SSHInfo(ctx).Port
}

// FirewallStatus reports the firewall's state and rules.
func (s *SecurityOps) FirewallStatus(ctx context.Context) (agentproto.FirewallStatus, error) {
	st := agentproto.FirewallStatus{Rules: []agentproto.FirewallRule{}, SSHPort: s.sshPort(ctx), PanelPort: s.PanelPort}
	st.Installed = s.ufwInstalled()
	if !st.Installed {
		return st, nil
	}
	st.Active = s.ufwActive(ctx)
	st.DefaultIncoming, st.DefaultOutgoing = s.ufwDefaults()
	ids, err := s.ufwRules(ctx)
	if err != nil {
		return st, err
	}
	for _, id := range ids {
		st.Rules = append(st.Rules, parseUFWRule(id))
	}
	markProtecting(st.Rules, st.SSHPort, "ssh")
	markProtecting(st.Rules, st.PanelPort, "panel")
	s.mu.Lock()
	if s.pending != nil {
		st.Pending = &agentproto.FirewallPending{ID: s.pending.ID, Summary: s.pending.Summary, Expires: s.pending.Expires}
	}
	s.mu.Unlock()
	return st, nil
}

// markProtecting labels the rule that keeps port p reachable when it is the
// only one that does; with two such rules either can go.
func markProtecting(rules []agentproto.FirewallRule, p int, what string) {
	if p <= 0 {
		return
	}
	idx := -1
	for i, r := range rules {
		if openTo(r, p) {
			if idx >= 0 {
				return
			}
			idx = i
		}
	}
	if idx >= 0 && rules[idx].Protects == "" {
		rules[idx].Protects = what
	}
}

type firewallChangeParams agentproto.FirewallChangeParams

func (p firewallChangeParams) Validate() error {
	switch p.Action {
	case "enable", "disable":
		if p.Rule != nil || p.RuleID != "" {
			return errors.New("enable and disable take no rule")
		}
	case "add":
		if p.Rule == nil {
			return errors.New("add needs a rule")
		}
		return validRuleSpec(*p.Rule)
	case "delete":
		if p.RuleID == "" || len(p.RuleID) > 300 || strings.ContainsAny(p.RuleID, "\x00\n\r") {
			return errors.New("delete needs a rule")
		}
	default:
		return errors.New("action must be enable, disable, add or delete")
	}
	return nil
}

func validRuleSpec(r agentproto.FirewallRuleSpec) error {
	switch r.Action {
	case "allow", "deny", "limit":
	default:
		return errors.New("the rule's action must be allow, deny or limit")
	}
	switch r.Proto {
	case "tcp", "udp", "any":
	default:
		return errors.New("the protocol must be tcp, udp or any")
	}
	if r.Port != "" {
		m := fwPortRe.FindStringSubmatch(r.Port)
		if m == nil {
			return errors.New("the port must be a number (22) or a range (1000:2000)")
		}
		lo, _ := strconv.Atoi(m[1])
		if lo < 1 || lo > 65535 {
			return errors.New("ports go from 1 to 65535")
		}
		if m[2] != "" {
			hi, _ := strconv.Atoi(m[2])
			if hi <= lo || hi > 65535 {
				return errors.New("a port range must go from a lower to a higher port, up to 65535")
			}
			if r.Proto == "any" {
				return errors.New("a port range needs a protocol (tcp or udp)")
			}
		}
	} else if r.Proto != "any" {
		return errors.New("a protocol needs a port")
	} else if r.From == "any" {
		return errors.New("a rule for every port needs a source address")
	}
	if r.Action == "limit" && (r.Port == "" || r.Proto == "udp") {
		return errors.New("rate limits apply to a TCP port")
	}
	if r.From != "any" {
		if _, err := netip.ParsePrefix(r.From); err != nil {
			if _, err := netip.ParseAddr(r.From); err != nil {
				return errors.New("the source must be any, an IP address or a network such as 203.0.113.0/24")
			}
		}
	}
	if !fwCommentRe.MatchString(r.Comment) {
		return errors.New("comments use up to 60 letters, digits, spaces and . _ : / ( ) + -")
	}
	return nil
}

// ufwArgs is the UFW command that adds r.
func ufwArgs(r agentproto.FirewallRuleSpec) []string {
	args := []string{r.Action}
	if r.Proto != "any" {
		args = append(args, "proto", r.Proto)
	}
	args = append(args, "from", r.From, "to", "any")
	if r.Port != "" {
		args = append(args, "port", r.Port)
	}
	if r.Comment != "" {
		args = append(args, "comment", r.Comment)
	}
	return args
}

// FirewallChange applies one change.
func (s *SecurityOps) FirewallChange(ctx context.Context, p agentproto.FirewallChangeParams) (agentproto.FirewallChangeResult, error) {
	if !s.ufwInstalled() {
		return agentproto.FirewallChangeResult{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the firewall (ufw) is not installed"}
	}
	s.fwMu.Lock()
	defer s.fwMu.Unlock()
	st, err := s.FirewallStatus(ctx)
	if err != nil {
		return agentproto.FirewallChangeResult{}, err
	}
	// The automatic undo restores the firewall as it was before the pending
	// change, so a change made in between would be lost with it. Turning the
	// firewall off is always safe and replaces the undo.
	if st.Pending != nil && p.Action != "disable" {
		return agentproto.FirewallChangeResult{}, &agentproto.Error{Code: agentproto.CodeConflict, Message: "confirm or wait out the previous firewall change first"}
	}
	switch p.Action {
	case "enable":
		return s.fwEnable(ctx, st)
	case "disable":
		if out, err := s.Stack.run(ctx, "ufw", "disable"); err != nil {
			return agentproto.FirewallChangeResult{}, cmdError("turning the firewall off", out, err)
		}
		s.dropPending("")
	case "add":
		if out, err := s.Stack.run(ctx, "ufw", ufwArgs(*p.Rule)...); err != nil {
			return agentproto.FirewallChangeResult{}, cmdError("adding the rule", out, err)
		}
	case "delete":
		return s.fwDelete(ctx, st, p)
	}
	return agentproto.FirewallChangeResult{}, nil
}

func (s *SecurityOps) fwEnable(ctx context.Context, st agentproto.FirewallStatus) (agentproto.FirewallChangeResult, error) {
	var res agentproto.FirewallChangeResult
	if st.Active {
		return res, nil
	}
	snap, err := s.snapshotUFW()
	if err != nil {
		return res, err
	}
	undo := func(err error) error {
		return withUndo(err, s.restoreUFW(context.WithoutCancel(ctx), snap, false))
	}
	if res.Added, err = s.keepWaysIn(ctx, st); err != nil {
		return res, undo(err)
	}
	if out, err := s.Stack.run(ctx, "ufw", "--force", "enable"); err != nil {
		return res, undo(cmdError("turning the firewall on", out, err))
	}
	if res.Pending, err = s.armRevert(snap, false, "Firewall turned on"); err != nil {
		return res, undo(err)
	}
	return res, nil
}

// keepWaysIn opens the owner's ways in before the firewall closes
// everything else.
func (s *SecurityOps) keepWaysIn(ctx context.Context, st agentproto.FirewallStatus) ([]string, error) {
	type way struct {
		port    int
		comment string
	}
	keep := []way{{st.SSHPort, "skpanel: SSH"}, {st.PanelPort, "skpanel: panel"}}
	if s.Stack.nginxInstalled() {
		keep = append(keep, way{80, "skpanel: websites (HTTP)"}, way{443, "skpanel: websites (HTTPS)"})
	}
	var added []string
	for _, k := range keep {
		if k.port <= 0 || slices.ContainsFunc(st.Rules, func(r agentproto.FirewallRule) bool { return openTo(r, k.port) }) {
			continue
		}
		spec := agentproto.FirewallRuleSpec{Action: "allow", Port: strconv.Itoa(k.port), Proto: "tcp", From: "any", Comment: k.comment}
		if out, err := s.Stack.run(ctx, "ufw", ufwArgs(spec)...); err != nil {
			return added, cmdError("adding the rule for port "+spec.Port, out, err)
		}
		added = append(added, spec.Port+"/tcp")
	}
	return added, nil
}

func (s *SecurityOps) fwDelete(ctx context.Context, st agentproto.FirewallStatus, p agentproto.FirewallChangeParams) (agentproto.FirewallChangeResult, error) {
	var res agentproto.FirewallChangeResult
	idx := slices.IndexFunc(st.Rules, func(r agentproto.FirewallRule) bool { return r.ID == p.RuleID })
	if idx < 0 {
		return res, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "that rule is no longer in the firewall"}
	}
	rule := st.Rules[idx]
	risky := rule.Protects != "" && st.Active
	if risky && !p.Force {
		what := map[string]string{"panel": "the panel"}[rule.Protects]
		return res, &agentproto.Error{Code: agentproto.CodeConflict, Message: "this rule is what keeps " + cmp.Or(what, "SSH") + " reachable; removing it could lock you out"}
	}
	var snap string
	var err error
	if risky {
		if snap, err = s.snapshotUFW(); err != nil {
			return res, err
		}
	}
	words := splitUFW(p.RuleID)
	if ci := slices.Index(words, "comment"); ci >= 0 {
		words = words[:ci] // UFW matches rules without their comment
	}
	if out, err := s.Stack.run(ctx, "ufw", append([]string{"--force", "delete"}, words...)...); err != nil {
		return res, cmdError("removing the rule", out, err)
	}
	if !risky {
		return res, nil
	}
	if res.Pending, err = s.armRevert(snap, true, "Removed the rule "+p.RuleID); err != nil {
		return res, withUndo(err, s.restoreUFW(context.WithoutCancel(ctx), snap, true))
	}
	return res, nil
}

// snapshotUFW copies UFW's files aside so a change can be undone.
func (s *SecurityOps) snapshotUFW() (string, error) {
	dir := filepath.Join(s.Stack.path(s.StateDir), fwSnapshotDir)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, f := range ufwFiles {
		b, err := os.ReadFile(s.Stack.path(f))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// restoreUFW puts a snapshot back and applies it.
func (s *SecurityOps) restoreUFW(ctx context.Context, dir string, wasOn bool) error {
	for _, f := range ufwFiles {
		b, err := os.ReadFile(filepath.Join(dir, filepath.Base(f)))
		if err != nil {
			continue
		}
		mode := os.FileMode(0o640)
		if fi, err := os.Stat(s.Stack.path(f)); err == nil {
			mode = fi.Mode().Perm()
		}
		if err := atomicfile.Write(s.Stack.path(f), b, mode); err != nil {
			return err
		}
	}
	var out []byte
	var err error
	if wasOn {
		out, err = s.Stack.run(ctx, "ufw", "reload")
	} else {
		out, err = s.Stack.run(ctx, "ufw", "disable")
	}
	if err != nil {
		return cmdError("restoring the firewall", out, err)
	}
	return nil
}

// armRevert schedules the undo of a change and records it on disk, so an
// agent restart inside the window still undoes it.
// If the undo cannot be recorded, the change must not stay: the caller
// undoes it at once.
func (s *SecurityOps) armRevert(snapshot string, wasOn bool, summary string) (*agentproto.FirewallPending, error) {
	id := make([]byte, 8)
	_, _ = rand.Read(id) // crypto/rand does not fail on Linux
	p := &fwPending{ID: hex.EncodeToString(id), Summary: summary, Expires: time.Now().Add(s.window()).Unix(), WasOn: wasOn, Snapshot: snapshot}
	b, err := json.Marshal(p)
	if err == nil {
		err = atomicfile.Write(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile), b, 0o600)
	}
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "the change was undone because its automatic undo could not be recorded: " + err.Error()}
	}
	s.mu.Lock()
	s.pending = p
	s.timer = time.AfterFunc(s.window(), func() { s.revert(p.ID) })
	s.mu.Unlock()
	return &agentproto.FirewallPending{ID: p.ID, Summary: p.Summary, Expires: p.Expires}, nil
}

// withUndo adds a failed undo to the error that caused it: the firewall may
// then not be as it was, and the owner must know to look.
func withUndo(err, undo error) error {
	if undo == nil {
		return err
	}
	msg := err.Error()
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		msg = ae.Message
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: msg + "; undoing the change also failed, so check the firewall: " + undo.Error()}
}

// revert undoes the pending change if it is still the one with id.
func (s *SecurityOps) revert(id string) {
	s.fwMu.Lock()
	defer s.fwMu.Unlock()
	s.mu.Lock()
	p := s.pending
	if p == nil || p.ID != id {
		s.mu.Unlock()
		return
	}
	s.pending, s.timer = nil, nil
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err := s.restoreUFW(ctx, p.Snapshot, p.WasOn)
	if s.Log != nil {
		s.Log.Warn("firewall change not confirmed in time; undone", "change", p.Summary, "err", err)
	}
	s.clearPending()
}

func (s *SecurityOps) clearPending() {
	_ = os.Remove(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile))
}

// FirewallConfirm keeps the pending change.
func (s *SecurityOps) FirewallConfirm(id string) error {
	if !s.dropPending(id) {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "there is no firewall change waiting for confirmation (it may have been undone already)"}
	}
	return nil
}

// dropPending forgets the pending change without undoing it: the one with
// id, or any when id is "". It reports whether there was one.
func (s *SecurityOps) dropPending(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil || (id != "" && s.pending.ID != id) {
		return false
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.pending, s.timer = nil, nil
	s.clearPending()
	return true
}

// resumePending picks up a change recorded before an agent restart: undone
// now if its window has passed, otherwise on time.
func (s *SecurityOps) resumePending() {
	b, err := os.ReadFile(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile))
	if err != nil {
		return
	}
	var p fwPending
	if json.Unmarshal(b, &p) != nil || p.ID == "" {
		s.clearPending()
		return
	}
	left := time.Until(time.Unix(p.Expires, 0))
	if left < 0 {
		left = 0
	}
	s.mu.Lock()
	s.pending = &p
	s.timer = time.AfterFunc(left, func() { s.revert(p.ID) })
	s.mu.Unlock()
}

type firewallConfirmParams agentproto.FirewallConfirmParams

func (p firewallConfirmParams) Validate() error {
	if len(p.ID) != 16 {
		return errors.New("invalid change id")
	}
	return nil
}

// ufwOnly refuses firewall changes on a system whose firewall tool the
// panel does not drive (only ufw is implemented).
func (s *SecurityOps) ufwOnly() error {
	if s.Stack.OS == nil || s.Stack.OS.Firewall != "ufw" {
		return &agentproto.Error{Code: agentproto.CodeUnsupported, Message: "the panel cannot manage this system's firewall yet"}
	}
	return nil
}

func registerFirewallOps(s *Server, sec *SecurityOps) {
	if sec.Stack.OS != nil && sec.Stack.OS.Firewall == "ufw" {
		sec.resumePending()
	}
	s.Register(Op{Name: agentproto.OpFirewallStatus, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.FirewallStatus, error) {
		if err := sec.ufwOnly(); err != nil {
			return agentproto.FirewallStatus{}, err
		}
		return sec.FirewallStatus(ctx)
	})})
	s.Register(Op{Name: agentproto.OpFirewallChange, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p firewallChangeParams) (agentproto.FirewallChangeResult, error) {
		if err := sec.ufwOnly(); err != nil {
			return agentproto.FirewallChangeResult{}, err
		}
		return sec.FirewallChange(ctx, agentproto.FirewallChangeParams(p))
	})})
	s.Register(Op{Name: agentproto.OpFirewallConfirm, Handle: Typed(func(_ context.Context, p firewallConfirmParams) (struct{}, error) {
		return struct{}{}, sec.FirewallConfirm(p.ID)
	})})
}
