package sites

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/gitrepo"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

const (
	deployJobKind = "site.deploy"
	deployHistory = 30
	// How long a repository may take to answer the panel's check before it is given up on.
	deployCheckWait = 90 * time.Second
)

// DeployRequest is the repository branch a website deploys from.
type DeployRequest struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Auto   bool   `json:"auto"`
}

type Deploy struct {
	JobID      string    `json:"job_id"`
	State      string    `json:"state"`
	Error      string    `json:"error,omitempty"`
	Commit     string    `json:"commit,omitempty"`
	Subject    string    `json:"subject,omitempty"`
	Auto       bool      `json:"auto"`
	By         string    `json:"by,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

type DeployStatus struct {
	Connected bool   `json:"connected"`
	Repo      string `json:"repo,omitempty"`
	Name      string `json:"name,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Auto      bool   `json:"auto"`
	// SSH is whether Git reaches the repository over SSH, with the deploy key.
	SSH        bool      `json:"ssh"`
	CheckError string    `json:"check_error,omitempty"`
	CheckedAt  time.Time `json:"checked_at,omitzero"`
	PublicKey  string    `json:"public_key"`
	// Folder is the folder in the site's home the code goes into.
	Folder  string   `json:"folder"`
	Deploys []Deploy `json:"deploys"`
}

type gitConfig struct {
	Repo, Branch string
	Auto         bool
}

func deployable(site Site) error {
	if (site.Kind == "node" || site.Kind == "python") && site.App == nil {
		return fault.Invalid("Set up the app in the App tab first.")
	}
	return nil
}

func codeFolder(site Site) string {
	if site.App != nil {
		return "app"
	}
	return "public"
}

func (svc *Service) gitConfig(ctx context.Context, siteID int64) (gitConfig, bool, error) {
	var c gitConfig
	err := svc.db.QueryRowContext(ctx, `SELECT repo, branch, auto_deploy FROM site_git WHERE site_id = ?`, siteID).Scan(&c.Repo, &c.Branch, &c.Auto)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

// DeployStatus is the website's repository, its deploy key and its latest deploys, newest first.
func (svc *Service) DeployStatus(ctx context.Context, site Site) (DeployStatus, error) {
	st := DeployStatus{Folder: codeFolder(site), Deploys: []Deploy{}}
	var key agentproto.DeployKey
	if err := svc.agent.Call(ctx, agentproto.OpDeployKey, agentproto.DeployParams{Slug: site.Slug}, &key); err != nil {
		return st, err
	}
	st.PublicKey = key.PublicKey
	var checked int64
	err := svc.db.QueryRowContext(ctx, `SELECT repo, branch, auto_deploy, check_error, checked_at FROM site_git WHERE site_id = ?`, site.ID).
		Scan(&st.Repo, &st.Branch, &st.Auto, &st.CheckError, &checked)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return st, err
	}
	if err == nil {
		st.Connected, st.Name, st.SSH = true, gitrepo.Name(st.Repo), gitrepo.SSH(st.Repo)
		if checked > 0 {
			st.CheckedAt = time.Unix(checked, 0).UTC()
		}
	}
	st.Deploys, err = svc.deploys(ctx, site.ID)
	return st, err
}

func (svc *Service) deploys(ctx context.Context, siteID int64) ([]Deploy, error) {
	rows, err := svc.db.QueryContext(ctx, `
		SELECT j.id, j.state, j.error, d.commit_sha, d.subject, d.auto, COALESCE(u.email, ''), j.created_at, j.finished_at
		FROM site_deploys d JOIN jobs j ON j.id = d.job_id LEFT JOIN users u ON u.id = j.actor_id
		WHERE d.site_id = ? ORDER BY j.created_at DESC, d.rowid DESC LIMIT ?`, siteID, deployHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Deploy{}
	for rows.Next() {
		var d Deploy
		var started, finished int64
		if err := rows.Scan(&d.JobID, &d.State, &d.Error, &d.Commit, &d.Subject, &d.Auto, &d.By, &started, &finished); err != nil {
			return nil, err
		}
		d.StartedAt = time.Unix(started, 0).UTC()
		if finished > 0 {
			d.FinishedAt = time.Unix(finished, 0).UTC()
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// ConnectRepo saves the repository branch the website deploys from, once Git has reached it,
// and deploys it when it is new. Turning automatic deploys on or off alone deploys nothing.
func (svc *Service) ConnectRepo(ctx context.Context, site Site, req DeployRequest, actorID int64) (*jobs.Job, error) {
	if err := deployable(site); err != nil {
		return nil, err
	}
	c := gitConfig{Repo: gitrepo.Normalize(req.Repo), Branch: strings.TrimSpace(req.Branch), Auto: req.Auto}
	if err := gitrepo.ValidURL(c.Repo); err != nil {
		return nil, err
	}
	if err := gitrepo.ValidBranch(c.Branch); err != nil {
		return nil, err
	}
	old, connected, err := svc.gitConfig(ctx, site.ID)
	if err != nil {
		return nil, err
	}
	if connected && old.Repo == c.Repo && old.Branch == c.Branch {
		_, err := svc.db.ExecContext(ctx, `UPDATE site_git SET auto_deploy = ? WHERE site_id = ?`, c.Auto, site.ID)
		return nil, err
	}
	if svc.jobs.Busy(site.target()) {
		return nil, jobs.ErrBusy
	}
	if _, err := svc.checkRepo(ctx, site, c); err != nil {
		return nil, err
	}
	if _, err := svc.db.ExecContext(ctx, `
		INSERT INTO site_git (site_id, repo, branch, auto_deploy) VALUES (?, ?, ?, ?)
		ON CONFLICT (site_id) DO UPDATE SET repo = excluded.repo, branch = excluded.branch, auto_deploy = excluded.auto_deploy, check_error = '', checked_at = 0`,
		site.ID, c.Repo, c.Branch, c.Auto); err != nil {
		return nil, err
	}
	job, err := svc.startDeploy(ctx, site, c, actorID, "")
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// checkRepo asks the repository for the branch's latest commit, and says in plain words why it
// could not.
func (svc *Service) checkRepo(ctx context.Context, site Site, c gitConfig) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, deployCheckWait)
	defer cancel()
	var res agentproto.DeployResult
	if err := svc.agent.Call(ctx, agentproto.OpDeployCheck, agentproto.DeployParams{Slug: site.Slug, Repo: c.Repo, Branch: c.Branch}, &res); err != nil {
		if ctx.Err() != nil {
			return "", fault.Invalid("The Git host did not answer in time.")
		}
		return "", err
	}
	switch {
	case res.Failed:
		return "", fault.Invalid(gitrepo.Explain(res.Output))
	case res.Commit == "":
		return "", fault.Invalid(gitrepo.NoBranch)
	}
	return res.Commit, nil
}

// DeployNow deploys the latest commit of the website's branch.
func (svc *Service) DeployNow(ctx context.Context, site Site, actorID int64) (jobs.Job, error) {
	if err := deployable(site); err != nil {
		return jobs.Job{}, err
	}
	c, connected, err := svc.gitConfig(ctx, site.ID)
	if err != nil {
		return jobs.Job{}, err
	}
	if !connected {
		return jobs.Job{}, fault.Invalid("Connect a Git repository first.")
	}
	return svc.startDeploy(ctx, site, c, actorID, "")
}

// DisconnectRepo stops deploying the website from Git and removes its deploy key. The code and
// the list of past deploys stay.
func (svc *Service) DisconnectRepo(ctx context.Context, site Site) error {
	if svc.jobs.Busy(site.target()) {
		return jobs.ErrBusy
	}
	if _, err := svc.db.ExecContext(ctx, `DELETE FROM site_git WHERE site_id = ?`, site.ID); err != nil {
		return err
	}
	return svc.agent.Call(ctx, agentproto.OpDeployForget, agentproto.DeployParams{Slug: site.Slug}, nil)
}

// startDeploy fetches the code, then installs the website's packages. An automatic deploy names
// the commit it set out to deploy, so a commit that fails is not tried again and again.
func (svc *Service) startDeploy(ctx context.Context, site Site, c gitConfig, actorID int64, expect string) (jobs.Job, error) {
	auto := actorID == 0
	fetch := jobs.Step{Name: "Get the code from " + gitrepo.Name(c.Repo) + " (" + c.Branch + ")", Run: func(ctx context.Context, p *jobs.Progress) error {
		if _, err := svc.db.ExecContext(ctx, `INSERT INTO site_deploys (job_id, site_id, auto, commit_sha) VALUES (?, ?, ?, ?)`,
			p.JobID(), site.ID, auto, expect); err != nil {
			return err
		}
		var res agentproto.DeployResult
		err := svc.agent.Call(ctx, agentproto.OpDeployFetch, agentproto.DeployParams{Slug: site.Slug, Kind: site.Kind, Repo: c.Repo, Branch: c.Branch}, &res)
		if res.Output != "" {
			p.Logf("%s", res.Output)
		}
		if err != nil {
			return err
		}
		if res.Failed {
			return jobs.Message(gitrepo.Explain(res.Output))
		}
		p.Logf("The code is now at %.7s: %s", res.Commit, res.Subject)
		_, err = svc.db.ExecContext(ctx, `UPDATE site_deploys SET commit_sha = ?, subject = ? WHERE job_id = ?`, res.Commit, res.Subject, p.JobID())
		return err
	}}
	steps := append([]jobs.Step{fetch}, svc.depsSteps(site)...)
	return svc.jobs.Submit(ctx, deployJobKind, site.target(), "Deploy "+site.Display, actorID, steps, nil)
}
