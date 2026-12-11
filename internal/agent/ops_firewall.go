package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Turning the firewall on, or removing a rule that keeps SSH or the panel reachable, is undone
// unless the panel confirms it in time (commit-confirm, as on routers).

const (
	ufwBin          = "/usr/sbin/ufw"
	fwPendingFile   = "firewall-pending.json"
	fwSnapshotDir   = "firewall-snapshot"
	defaultFWWindow = 60 * time.Second
)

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

func (s *SecurityOps) confirmWindow() time.Duration {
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

func (s *SecurityOps) sshPort(ctx context.Context) int {
	return s.Stack.SSHInfo(ctx).Port
}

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
		return s.fwAdd(ctx, st, *p.Rule)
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

// ufw uses the first rule that matches, so a block goes first to win over the allows;
// it can also block the way in, so on a running firewall it undoes itself unless confirmed.
func (s *SecurityOps) fwAdd(ctx context.Context, st agentproto.FirewallStatus, r agentproto.FirewallRuleSpec) (agentproto.FirewallChangeResult, error) {
	var res agentproto.FirewallChangeResult
	args := ufwArgs(r)
	if r.Action != "deny" {
		if out, err := s.Stack.run(ctx, "ufw", args...); err != nil {
			return res, cmdError("adding the rule", out, err)
		}
		return res, nil
	}
	if i := slices.IndexFunc(st.Rules, func(x agentproto.FirewallRule) bool { return sameTraffic(x, r) }); i >= 0 {
		// ufw would keep that rule where it is and skip the block without an error.
		if st.Rules[i].Action == "deny" {
			return res, nil
		}
		return res, &agentproto.Error{Code: agentproto.CodeConflict, Message: "the rule \"" + st.Rules[i].ID + "\" lets this in; remove it first, then add the block"}
	}
	var snap string
	var err error
	if st.Active {
		if snap, err = s.snapshotUFW(); err != nil {
			return res, err
		}
	}
	if out, err := s.Stack.run(ctx, "ufw", append([]string{"prepend"}, args...)...); err != nil {
		return res, cmdError("adding the rule", out, err)
	}
	if !st.Active {
		return res, nil
	}
	if res.Pending, err = s.armRevert(snap, true, "Blocked "+strings.Join(args[1:], " ")); err != nil {
		return res, withUndo(err, s.restoreUFW(context.WithoutCancel(ctx), snap, true))
	}
	return res, nil
}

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
		words = words[:ci]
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
