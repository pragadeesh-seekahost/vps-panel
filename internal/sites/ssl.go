package sites

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const RenewBefore = 30 * 24 * time.Hour

func (svc *Service) IssueCert(ctx context.Context, id int64, actorID int64) (jobs.Job, error) {
	if svc.acme == nil {
		return jobs.Job{}, fault.Invalid("certificates are not available on this server")
	}
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, err
	}
	renewal := site.State == StateError && !site.SSLExpires.IsZero()
	if site.State != StateActive && !renewal {
		return jobs.Job{}, fault.Invalid("the site must be set up successfully before it can get a certificate")
	}
	if site.Busy {
		return jobs.Job{}, jobs.ErrBusy
	}
	first := site.SSLExpires.IsZero()
	if first {
		svc.setSSL(ctx, id, SSLPending, "")
	}
	steps := svc.certSteps(site, first)
	return svc.jobs.Submit(ctx, "site.ssl", site.target(), "Certificate for "+site.Display, actorID, steps, func(ctx context.Context, err error) {
		if err == nil {
			return
		}
		state := SSLError
		if !site.SSLExpires.IsZero() && site.SSLExpires.After(svc.now()) {
			state = SSLActive
		}
		svc.setSSL(ctx, id, state, err.Error())
	})
}

func (svc *Service) certSteps(site Site, first bool) []jobs.Step {
	var all, hosts []string
	var certPEM, keyPEM string
	var notAfter time.Time
	return []jobs.Step{
		{Name: "Check that the domains point to this server", Run: func(ctx context.Context, p *jobs.Progress) error {
			if cur, err := svc.Get(ctx, site.ID); err == nil {
				site = cur
			}
			all = stack.CertHosts(site.spec())
			ok, failed := svc.acme.Preflight(ctx, svc.agent, all)
			for _, h := range all {
				if msg, bad := failed[h]; bad {
					p.Logf("✗ %s %s", display(h), msg)
				} else {
					p.Logf("✓ %s", display(h))
				}
			}
			canonical := stack.CanonicalHost(site.spec())
			if !slices.Contains(ok, canonical) {
				return fmt.Errorf("%s %s. Point the domain's DNS to this server and try again; DNS changes can take a while to spread", display(canonical), failed[canonical])
			}
			if len(failed) > 0 {
				p.Logf("The certificate will cover only the names that passed.")
			}
			hosts = ok
			return nil
		}},
		{Name: "Request a certificate from Let's Encrypt", Run: func(ctx context.Context, p *jobs.Progress) error {
			var err error
			certPEM, keyPEM, notAfter, err = svc.acme.Obtain(ctx, svc.agent, hosts, p.Logf)
			if err == nil {
				p.Logf("Issued for %s, valid until %s", strings.Join(hosts, ", "), notAfter.Format("2 Jan 2006"))
			}
			return err
		}},
		{Name: "Install the certificate and switch on HTTPS", Run: func(ctx context.Context, p *jobs.Progress) error {
			return svc.installCert(ctx, p, site, certPEM, keyPEM, notAfter, hosts, SourceLetsEncrypt, first)
		}},
	}
}

func uncovered(s Site) []string {
	if s.SSLState == SSLActive && !s.SSLExpires.IsZero() && s.SSLSource == SourceLetsEncrypt {
		var out []string
		for _, h := range stack.CertHosts(s.spec()) {
			if !slices.Contains(s.SSLHosts, h) {
				out = append(out, h)
			}
		}
		return out
	}
	return nil
}

func (svc *Service) extendCertStep(site Site) jobs.Step {
	return jobs.Step{Name: "Extend the certificate to the new names", Run: func(ctx context.Context, p *jobs.Progress) error {
		if svc.acme == nil {
			return nil
		}
		for _, st := range svc.certSteps(site, false) {
			if err := st.Run(ctx, p); err != nil {
				p.Logf("The certificate was not extended (%v). The site still uses its current certificate; get a new one from the HTTPS card once the new names point here.", err)
				svc.setSSL(ctx, site.ID, SSLActive, "the certificate does not cover the names added last: "+err.Error())
				return nil
			}
		}
		return nil
	}}
}

func (svc *Service) setSSL(ctx context.Context, id int64, state, msg string) {
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = ?, ssl_error = ? WHERE id = ?`, state, format.Truncate(msg, 1000), id); err != nil {
		svc.log.Error("site ssl state", "site", id, "err", err)
	}
}

func (svc *Service) RenewDue(ctx context.Context) error {
	list, err := svc.Serving(ctx)
	if err != nil {
		return err
	}
	for _, s := range list {
		if s.SSLExpires.IsZero() || s.SSLSource == SourceCustom || s.SSLExpires.Sub(svc.now()) > RenewBefore {
			continue
		}
		if _, err := svc.IssueCert(ctx, s.ID, 0); err != nil && !errors.Is(err, jobs.ErrBusy) {
			svc.log.Warn("renewal not started", "site", s.Domain, "err", err)
		} else if err == nil {
			svc.log.Info("renewing certificate", "site", s.Domain, "expires", s.SSLExpires)
		}
	}
	return nil
}

func (svc *Service) Tasks() []schedule.Task {
	if svc.acme == nil {
		return nil
	}
	return []schedule.Task{{Name: "certificate renewals", First: 2 * time.Minute, Every: 12 * time.Hour, Run: svc.RenewDue}}
}
