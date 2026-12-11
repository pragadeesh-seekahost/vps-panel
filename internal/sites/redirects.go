package sites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func (svc *Service) SetRedirects(ctx context.Context, id int64, in []agentproto.Redirect, actorID int64) (Site, jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	site, err := svc.Get(ctx, id)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	switch {
	case site.State == StateDeleting:
		return Site{}, jobs.Job{}, fault.Invalid("this site is being deleted")
	case site.State == StateCreating:
		return Site{}, jobs.Job{}, fault.Invalid("the site is still being set up")
	case site.Busy:
		return Site{}, jobs.Job{}, jobs.ErrBusy
	}
	saved := make(map[string]bool, len(site.Redirects))
	for _, r := range site.Redirects {
		saved[r.From] = true
	}
	rs := make([]agentproto.Redirect, 0, len(in))
	for _, r := range in {
		n := stack.NormalizeRedirect(r)
		if saved[r.From] {
			// The page sends every redirect back on each save; decoding a saved path again would change it.
			n.From = r.From
		}
		rs = append(rs, n)
	}
	next := site
	next.Redirects = rs
	if err := stack.ValidateSite(next.spec()); err != nil {
		return Site{}, jobs.Job{}, fault.Invalid(err.Error())
	}
	if err := svc.saveRedirects(ctx, id, rs); err != nil {
		return Site{}, jobs.Job{}, err
	}
	restore := func(ctx context.Context) {
		if err := svc.saveRedirects(context.WithoutCancel(ctx), id, site.Redirects); err != nil {
			svc.log.Error("restoring redirects", "site", site.Domain, "err", err)
		}
	}
	title := fmt.Sprintf("Update redirects on %s (%d)", site.Display, len(rs))
	job, err := svc.applyJobThen(ctx, next, "site.redirects", title, actorID, func(ctx context.Context, err error) {
		if err != nil {
			restore(ctx)
		}
	})
	if err != nil {
		restore(ctx)
		return Site{}, jobs.Job{}, err
	}
	return next, job, nil
}

func (svc *Service) saveRedirects(ctx context.Context, id int64, rs []agentproto.Redirect) error {
	return svc.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM site_redirects WHERE site_id = ?`, id); err != nil {
			return err
		}
		for i, r := range rs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO site_redirects (site_id, position, source, target, code) VALUES (?, ?, ?, ?, ?)`,
				id, i, r.From, r.To, r.Code); err != nil {
				return err
			}
		}
		return nil
	})
}
