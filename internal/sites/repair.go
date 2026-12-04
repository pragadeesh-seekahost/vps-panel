package sites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

// Repair. The database holds what every site should look like; the server
// holds files rendered from it. A repair renders them again and puts back
// anything missing, changed by hand or written by an older panel, reloading
// only what changed. It runs for one site, for everything (owners and
// admins), and by itself once after every panel update.

// RepairAllTarget locks a repair of everything; one runs at a time.
const RepairAllTarget = "repair:all"

// repairedVersionKey stores the panel version everything was last repaired
// for (settings table).
const repairedVersionKey = "repair.version"

// CheckSite compares the site's files on the server with its settings.
func (svc *Service) CheckSite(ctx context.Context, site Site) (agentproto.SiteCheck, error) {
	var res agentproto.SiteCheck
	err := svc.agent.Call(ctx, agentproto.OpSiteCheck, site.spec(), &res)
	return res, err
}

// DescribeProblem says in plain words what is wrong with a path.
func DescribeProblem(p agentproto.ConfigProblem) string {
	switch p.Problem {
	case agentproto.ProblemMissing:
		return p.Path + " is missing"
	case agentproto.ProblemChanged:
		return p.Path + " was changed outside the panel"
	case agentproto.ProblemPermissions:
		return p.Path + " has the wrong permissions"
	case agentproto.ProblemLeftOver:
		return p.Path + " is left over from an earlier setting"
	case agentproto.ProblemNoUser:
		return "the system user " + p.Path + " is missing"
	case agentproto.ProblemNoCert:
		return "the certificate file " + p.Path + " is missing; issue or upload the certificate again"
	}
	return p.Path + ": " + p.Problem
}

// repairSteps repairs one site: its configuration (vhost, PHP pool or app,
// user and folders), cron jobs and SSH access. The site is read again when
// the step runs, so a repair never applies settings older than the latest.
func (svc *Service) repairSteps(id int64, label string) []jobs.Step {
	var site Site
	return []jobs.Step{
		{Name: "Check and put back " + label + "'s configuration", Run: func(ctx context.Context, p *jobs.Progress) error {
			var err error
			if site, err = svc.Get(ctx, id); err != nil {
				return err
			}
			check, err := svc.CheckSite(ctx, site)
			if err != nil {
				return err
			}
			if len(check.Problems) == 0 {
				p.Logf("Everything matched the panel's settings.")
			}
			for _, pr := range check.Problems {
				p.Logf("%s", DescribeProblem(pr))
				if pr.Problem == agentproto.ProblemNoCert {
					return errors.New("the certificate files are missing; issue or upload the certificate again (Overview tab, HTTPS)")
				}
			}
			if err := svc.agent.Call(ctx, agentproto.OpSiteApply, site.spec(), nil); err != nil {
				return err
			}
			after, err := svc.CheckSite(ctx, site)
			if err != nil {
				return err
			}
			if len(after.Problems) > 0 {
				msgs := make([]string, len(after.Problems))
				for i, pr := range after.Problems {
					msgs[i] = DescribeProblem(pr)
				}
				return fmt.Errorf("still different after the repair: %s", strings.Join(msgs, "; "))
			}
			if len(check.Problems) > 0 {
				p.Logf("Put back.")
			}
			return nil
		}},
		{Name: "Put back " + label + "'s cron jobs", Run: func(ctx context.Context, p *jobs.Progress) error {
			return svc.ResyncCron(ctx, site)
		}},
		{Name: "Put back " + label + "'s SSH and SFTP access", Run: func(ctx context.Context, p *jobs.Progress) error {
			return svc.db.Tx(ctx, func(tx *sql.Tx) error { return svc.applySSH(ctx, tx, site, "") })
		}},
	}
}

// RepairSite repairs one site as a job.
func (svc *Service) RepairSite(ctx context.Context, id int64, actorID int64) (jobs.Job, error) {
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, err
	}
	if site.State == StateCreating || site.State == StateDeleting {
		return jobs.Job{}, jobs.ErrBusy
	}
	return svc.jobs.SubmitTimeout(ctx, 15*time.Minute, "site.repair", site.target(), "Repair "+site.Display, actorID,
		svc.repairSteps(site.ID, site.Display), func(ctx context.Context, err error) {
			state := StateActive
			if err != nil {
				state = StateError
			}
			svc.setState(ctx, site.ID, state)
		})
}

// RepairAll repairs the server-wide settings and then every site. A site
// that fails does not stop the others; the job fails at the end, naming
// them. reason is shown in the job's title ("after the update to 1.2.0").
func (svc *Service) RepairAll(ctx context.Context, actorID int64, reason string, done func(context.Context, error)) (jobs.Job, error) {
	list, err := svc.List(ctx)
	if err != nil {
		return jobs.Job{}, err
	}
	ra := &repairAll{svc: svc, sites: len(list)}
	steps := []jobs.Step{{Name: "Server-wide settings", Run: ra.server}}
	for _, s := range list {
		if s.State == StateCreating || s.State == StateDeleting {
			continue
		}
		steps = append(steps, jobs.Step{Name: "Repair " + s.Display, Run: ra.site(s)})
	}
	steps = append(steps, jobs.Step{Name: "Summary", Run: ra.summary})
	title := "Repair the server and every site"
	if reason != "" {
		title += " " + reason
	}
	return svc.jobs.SubmitTimeout(ctx, 2*time.Hour, "repair.all", RepairAllTarget, title, actorID, steps, done)
}

// repairAll repairs the server and every site, carrying on past failures
// and listing them at the end.
type repairAll struct {
	svc    *Service
	sites  int
	failed []string
}

func (ra *repairAll) server(ctx context.Context, p *jobs.Progress) error {
	var res agentproto.ServerRepairResult
	if err := ra.svc.agent.Call(ctx, agentproto.OpServerRepair, struct{}{}, &res); err != nil {
		return err
	}
	for _, it := range res.Items {
		switch it.Result {
		case agentproto.RepairOK:
			p.Logf("%s: in order", it.Name)
		case agentproto.RepairRepaired:
			p.Logf("%s: put back", it.Name)
		default:
			p.Logf("%s: FAILED: %s", it.Name, it.Detail)
			ra.failed = append(ra.failed, it.Name)
		}
	}
	var pma agentproto.PMAStatus
	if err := ra.svc.agent.Call(ctx, agentproto.OpPMAStatus, struct{}{}, &pma); err != nil || !pma.Installed {
		return nil
	}
	var out agentproto.CommandOutput
	if err := ra.svc.agent.Call(ctx, agentproto.OpPMAInstall, struct{}{}, &out); err != nil {
		p.Logf("phpMyAdmin: FAILED: %v", err)
		ra.failed = append(ra.failed, "phpMyAdmin")
	} else {
		p.Logf("phpMyAdmin: in order")
	}
	return nil
}

// site repairs one site unless it changed since the job started: another
// change to it applies the latest settings itself.
func (ra *repairAll) site(s Site) func(context.Context, *jobs.Progress) error {
	svc, id, label := ra.svc, s.ID, s.Display
	siteSteps := svc.repairSteps(id, label)
	return func(ctx context.Context, p *jobs.Progress) error {
		if svc.jobs.Busy(s.target()) {
			p.Logf("Skipped: another change to %s is running; it applies the latest settings itself.", label)
			return nil
		}
		cur, err := svc.Get(ctx, id)
		if errors.Is(err, fault.ErrNotFound) {
			p.Logf("Skipped: %s was deleted.", label)
			return nil
		}
		if err == nil && (cur.State == StateCreating || cur.State == StateDeleting) {
			p.Logf("Skipped: %s is being set up or deleted.", label)
			return nil
		}
		for _, st := range siteSteps {
			if err := st.Run(ctx, p); err != nil {
				p.Logf("FAILED (%s): %v", st.Name, err)
				ra.failed = append(ra.failed, label)
				svc.setState(ctx, id, StateError)
				return nil
			}
		}
		if cur, err := svc.Get(ctx, id); err == nil && cur.State == StateError {
			svc.setState(ctx, id, StateActive)
		}
		return nil
	}
}

func (ra *repairAll) summary(_ context.Context, p *jobs.Progress) error {
	if len(ra.failed) > 0 {
		return fmt.Errorf("could not repair: %s", strings.Join(ra.failed, ", "))
	}
	p.Logf("The server and all %d sites match the panel's settings.", ra.sites)
	return nil
}

// RepairAfterUpdate runs RepairAll once per panel version, so improvements
// to the configuration the panel writes reach every existing site. It is
// skipped before the web server is installed (there is nothing to repair)
// and on development builds. An error means the agent could not be asked
// yet (it may still be starting); the caller tries again.
func (svc *Service) RepairAfterUpdate(ctx context.Context, panelVersion string) error {
	if panelVersion == "" || strings.HasPrefix(panelVersion, "0.0.0") {
		return nil
	}
	var last string
	if _, err := svc.db.Setting(ctx, repairedVersionKey, &last); err != nil || last == panelVersion {
		return err
	}
	st, err := svc.Stack(ctx)
	var ae *agentproto.Error
	if errors.As(err, &ae) && ae.Code == agentproto.CodeUnsupported {
		return nil // nothing can be repaired on this system; the Overview says why
	}
	if err != nil {
		return err
	}
	if !st.Configured {
		// Nothing installed yet: the first installation writes everything.
		svc.markRepaired(ctx, panelVersion)
		return nil
	}
	_, err = svc.RepairAll(ctx, 0, "after the update to "+panelVersion, func(ctx context.Context, err error) {
		// Recorded even when a site failed: the job says which, and repeating
		// it at every restart would not help.
		svc.markRepaired(ctx, panelVersion)
	})
	if errors.Is(err, jobs.ErrBusy) {
		return nil
	}
	return err
}

func (svc *Service) markRepaired(ctx context.Context, panelVersion string) {
	if err := svc.db.SetSetting(context.WithoutCancel(ctx), repairedVersionKey, panelVersion); err != nil {
		svc.log.Error("recording the repair", "err", err)
	}
}

// RepairInterrupted repairs the sites whose change a panel restart cut off
// (a crash, kill -9, power loss). The agent writes each file whole, but a
// change spans several files and a reload: cut short, the vhost may be new
// while the PHP pool is old and nothing reloaded. Repair writes everything
// the panel's settings say and finishes an interrupted creation too.
//
// A deletion that was cut off is not repaired (that would bring back a site
// its owner removed); the site stays in error and can be deleted again.
// An error means the agent could not be asked yet; the caller tries again.
func (svc *Service) RepairInterrupted(ctx context.Context, cut []jobs.Job) error {
	slugs := map[string]bool{}
	deleting := map[string]bool{}
	for _, j := range cut {
		slug, ok := strings.CutPrefix(j.Target, "site:")
		if !ok {
			continue
		}
		if j.Kind == "site.delete" {
			deleting[slug] = true
		}
		slugs[slug] = true
	}
	if len(slugs) == 0 {
		return nil
	}
	if _, err := svc.Stack(ctx); err != nil {
		var ae *agentproto.Error
		if errors.As(err, &ae) && ae.Code == agentproto.CodeUnsupported {
			return nil
		}
		return err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return err
	}
	for _, s := range list {
		if !slugs[s.Slug] {
			continue
		}
		if deleting[s.Slug] {
			svc.log.Warn("deletion cut off by a restart; delete the site again", "site", s.Domain)
			continue
		}
		if _, err := svc.RepairSite(ctx, s.ID, 0); err != nil && !errors.Is(err, jobs.ErrBusy) {
			svc.log.Warn("repair after an interrupted change not started", "site", s.Domain, "err", err)
			continue
		}
		svc.log.Info("repairing a site whose change a restart cut off", "site", s.Domain)
	}
	return nil
}
