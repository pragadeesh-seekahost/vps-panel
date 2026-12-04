package agent

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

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
