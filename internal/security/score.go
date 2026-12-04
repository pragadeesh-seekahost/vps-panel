package security

import (
	"context"
	"math"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

// Check results.
const (
	Pass = "pass"
	Warn = "warn" // half the points
	Fail = "fail"
	NA   = "na" // does not apply; left out of the score
)

// Check is one line of the security score.
type Check struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
	Weight   int    `json:"weight"`
	Fix      string `json:"fix,omitempty"`       // a one-click fix (see Fix)
	FixLabel string `json:"fix_label,omitempty"` //
	Link     string `json:"link,omitempty"`      // panel page where it is handled
}

type Overview struct {
	Score   int                      `json:"score"`
	Checks  []Check                  `json:"checks"`
	Audit   agentproto.SecurityAudit `json:"audit"`
	Malware MalwareSummary           `json:"malware"`
	Checked time.Time                `json:"checked"`
}

// Overview runs every check.
func (svc *Service) Overview(ctx context.Context, panelPort int) (Overview, error) {
	var a agentproto.SecurityAudit
	if err := svc.agent.Call(ctx, agentproto.OpSecurityAudit, nil, &a); err != nil {
		return Overview{}, err
	}
	list, err := svc.sites.List(ctx)
	if err != nil {
		return Overview{}, err
	}
	mal, err := svc.MalwareSummary(ctx)
	if err != nil {
		return Overview{}, err
	}
	checks := Evaluate(a, list, mal, panelPort, svc.now())
	return Overview{Score: Score(checks), Checks: checks, Audit: a, Malware: mal, Checked: svc.now().UTC()}, nil
}

// Score is the weighted share of passed checks, 0-100.
func Score(checks []Check) int {
	var got, total float64
	for _, c := range checks {
		switch c.Status {
		case Pass:
			got += float64(c.Weight)
		case Warn:
			got += float64(c.Weight) / 2
		case NA:
			continue
		}
		total += float64(c.Weight)
	}
	if total == 0 {
		return 100
	}
	return int(math.Round(100 * got / total))
}

// FixResult is what a one-click fix started.
type FixResult struct {
	Job     *jobs.Job                   `json:"job,omitempty"`
	Pending *agentproto.FirewallPending `json:"pending,omitempty"` // confirm it like any firewall change
	Added   []string                    `json:"added,omitempty"`
}

// Fix runs a check's one-click fix.
func (svc *Service) Fix(ctx context.Context, actorID int64, id string) (FixResult, error) {
	var res FixResult
	job := func(j jobs.Job, err error) (FixResult, error) {
		if err != nil {
			return res, err
		}
		res.Job = &j
		return res, nil
	}
	switch id {
	case "install_ufw":
		return job(svc.Install(ctx, actorID, "ufw"))
	case "install_fail2ban":
		return job(svc.Install(ctx, actorID, "fail2ban"))
	case "install_clamav":
		return job(svc.Install(ctx, actorID, "clamav"))
	case "install_updates":
		return job(svc.InstallUpdates(ctx, actorID))
	case "malware_scan":
		return job(svc.StartScan(ctx, actorID, 0, "manual"))
	case "firewall_enable":
		r, err := svc.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
		res.Pending, res.Added = r.Pending, r.Added
		return res, err
	case "fail2ban_setup":
		st, err := svc.Fail2ban(ctx)
		if err != nil {
			return res, err
		}
		return res, svc.Fail2banApply(ctx, st.Settings)
	case "auto_updates_on":
		return res, svc.SetAutoUpdates(ctx, true)
	case "ssh_root_keys", "ssh_passwords_off":
		st, err := svc.SSH(ctx)
		if err != nil {
			return res, err
		}
		next := st.Managed
		if id == "ssh_root_keys" {
			next.PermitRootLogin = "prohibit-password"
		} else {
			next.PasswordAuth = "no"
		}
		return res, svc.SSHApply(ctx, agentproto.SSHDApplyParams{Settings: next})
	}
	return res, fault.Invalid("unknown fix")
}
