package sites

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// RenewBefore is how long before expiry a certificate is renewed.
const RenewBefore = 30 * 24 * time.Hour

// IssueCert obtains (or renews) a Let's Encrypt certificate for the site and
// switches it to HTTPS.
func (svc *Service) IssueCert(ctx context.Context, id int64, actorID int64) (jobs.Job, error) {
	if svc.acme == nil {
		return jobs.Job{}, fault.Invalid("certificates are not available on this server")
	}
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, err
	}
	// A site whose last change failed keeps serving its certificate, and
	// renewing it must not wait for that change to be fixed.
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
			state = SSLActive // the current certificate still works
		}
		svc.setSSL(ctx, id, state, err.Error())
	})
}

// certSteps check the site's names, obtain a Let's Encrypt certificate for
// those that point here (the main name must) and install it. The site is
// read again when the steps run, so a certificate always matches the
// site's names at that moment.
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

// uncovered lists the site's names its Let's Encrypt certificate does not
// cover (none for a site without one, or with its own certificate, which
// the panel cannot extend).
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

// extendCertStep follows a change that gave a site names its certificate
// does not cover: it obtains a new certificate for them. A name whose DNS
// does not point here yet is left out and reported; the change itself has
// been applied either way, so a failure here is a note, not a failed job.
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
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = ?, ssl_error = ? WHERE id = ?`, state, msg, id); err != nil {
		svc.log.Error("site ssl state", "site", id, "err", err)
	}
}

// RenewDue starts renewal jobs for certificates that expire soon.
func (svc *Service) RenewDue(ctx context.Context) {
	list, err := svc.List(ctx)
	if err != nil {
		svc.log.Warn("renewals", "err", err)
		return
	}
	for _, s := range list {
		// A site whose last change failed still serves HTTPS: renew it too.
		if s.SSLExpires.IsZero() || (s.State != StateActive && s.State != StateError) || s.SSLExpires.Sub(svc.now()) > RenewBefore {
			continue
		}
		if s.SSLSource == SourceCustom {
			continue // the owner renews their own certificate; the security score warns as it nears expiry
		}
		if _, err := svc.IssueCert(ctx, s.ID, 0); err != nil && !errors.Is(err, jobs.ErrBusy) {
			svc.log.Warn("renewal not started", "site", s.Domain, "err", err)
		} else if err == nil {
			svc.log.Info("renewing certificate", "site", s.Domain, "expires", s.SSLExpires)
		}
	}
}

// RunRenewals checks for due renewals shortly after start and twice a day.
func (svc *Service) RunRenewals(ctx context.Context) {
	if svc.acme == nil {
		return
	}
	t := time.NewTimer(2 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			svc.RenewDue(ctx)
			t.Reset(12 * time.Hour)
		}
	}
}
