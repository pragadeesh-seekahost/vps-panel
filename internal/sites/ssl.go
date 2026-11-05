package sites

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// RenewBefore is how long before expiry a certificate is renewed.
const RenewBefore = 30 * 24 * time.Hour

// IssueCert obtains (or renews) a Let's Encrypt certificate for the site and
// switches it to HTTPS.
func (svc *Service) IssueCert(ctx context.Context, id int64, actorID int64) (jobs.Job, error) {
	if svc.acme == nil {
		return jobs.Job{}, Invalid("certificates are not available on this server")
	}
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, err
	}
	if site.State != StateActive {
		return jobs.Job{}, Invalid("the site must be set up successfully before it can get a certificate")
	}
	if site.Busy {
		return jobs.Job{}, ErrBusy
	}
	first := site.SSLExpires.IsZero()
	if first {
		svc.setSSL(ctx, id, SSLPending, "")
	}
	all := stack.CertHosts(site.spec())
	var hosts []string
	var certPEM, keyPEM string
	var notAfter time.Time
	steps := []jobs.Step{
		{Name: "Check that the domains point to this server", Run: func(ctx context.Context, p *jobs.Progress) error {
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
			if err := svc.agent.Call(ctx, agentproto.OpSiteCert, agentproto.SiteCertParams{Slug: site.Slug, CertPEM: certPEM, KeyPEM: keyPEM}, nil); err != nil {
				return err
			}
			force := site.ForceHTTPS || first // new certificates redirect HTTP to HTTPS by default
			if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = 'active', ssl_expires = ?, ssl_error = '', ssl_hosts = ?, force_https = ? WHERE id = ?`,
				notAfter.Unix(), strings.Join(hosts, " "), boolInt(force), id); err != nil {
				return err
			}
			cur, err := svc.Get(ctx, id)
			if err != nil {
				return err
			}
			if err := svc.agent.Call(ctx, agentproto.OpSiteApply, cur.spec(), nil); err != nil {
				return err
			}
			// WordPress keeps its own address; move it to https too.
			if cur.Kind == "php" {
				if err := svc.WordPressToHTTPS(ctx, cur); err != nil {
					p.Logf("Note: WordPress could not be switched to https automatically: %v", err)
				} else if app, _ := svc.app(ctx, id); app != nil {
					p.Logf("WordPress now uses https://%s", stack.CanonicalHost(cur.spec()))
				}
			}
			return nil
		}},
	}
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
		if s.SSLExpires.IsZero() || s.State != StateActive || s.SSLExpires.Sub(svc.now()) > RenewBefore {
			continue
		}
		if _, err := svc.IssueCert(ctx, s.ID, 0); err != nil && !errors.Is(err, ErrBusy) {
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
