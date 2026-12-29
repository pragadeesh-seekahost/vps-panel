package sites

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// How often websites that deploy automatically ask their repository for new commits, and how
// many ask at once.
const (
	autoDeployEvery    = 2 * time.Minute
	autoDeployParallel = 4
)

type autoDeploySite struct {
	siteID int64
	config gitConfig
	last   string
}

// AutoDeploy deploys each website whose branch has moved on since its last deploy. A website
// already busy with something else is left for the next round. Websites are checked a few at a
// time, so a Git host that stops answering holds up only its own websites.
func (svc *Service) AutoDeploy(ctx context.Context) error {
	due, err := svc.autoDeploySites(ctx)
	if err != nil {
		return err
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	slots := make(chan struct{}, autoDeployParallel)
	for _, d := range due {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			if err := svc.autoDeployOne(ctx, d); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errors.Join(append(errs, ctx.Err())...)
}

func (svc *Service) autoDeployOne(ctx context.Context, d autoDeploySite) error {
	site, err := svc.Get(ctx, d.siteID)
	if err != nil || site.State != "active" || svc.jobs.Busy(site.target()) || deployable(site) != nil {
		return nil
	}
	head, err := svc.checkRepo(ctx, site, d.config)
	reason := ""
	if err != nil {
		reason = checkReason(err)
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE site_git SET check_error = ?, checked_at = ? WHERE site_id = ?`, reason, svc.now().Unix(), site.ID); err != nil {
		return err
	}
	if reason != "" || head == d.last {
		return nil
	}
	if _, err := svc.startDeploy(ctx, site, d.config, 0, head); err != nil {
		svc.log.Warn("automatic deploy", "site", site.Domain, "err", err)
	}
	return nil
}

func checkReason(err error) string {
	var inv fault.Invalid
	var ae *agentproto.Error
	switch {
	case errors.As(err, &inv):
		return string(inv)
	case errors.As(err, &ae):
		return "The repository could not be checked: " + ae.Message + "."
	}
	return "The repository could not be checked: " + err.Error() + "."
}

// autoDeploySites lists the websites that deploy automatically, each with the commit its latest
// deploy deployed or set out to.
func (svc *Service) autoDeploySites(ctx context.Context) ([]autoDeploySite, error) {
	rows, err := svc.db.QueryContext(ctx, `
		SELECT g.site_id, g.repo, g.branch, COALESCE((
			SELECT d.commit_sha FROM site_deploys d JOIN jobs j ON j.id = d.job_id
			WHERE d.site_id = g.site_id ORDER BY j.created_at DESC, d.rowid DESC LIMIT 1), '')
		FROM site_git g WHERE g.auto_deploy = 1 ORDER BY g.site_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []autoDeploySite
	for rows.Next() {
		d := autoDeploySite{config: gitConfig{Auto: true}}
		if err := rows.Scan(&d.siteID, &d.config.Repo, &d.config.Branch, &d.last); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}
