package sites

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// SSL sources.
const (
	SourceLetsEncrypt = "letsencrypt"
	SourceCustom      = "custom"
)

// CertUpload is a certificate the owner bought or made elsewhere.
type CertUpload struct {
	Certificate string `json:"certificate"` // PEM; may already include the chain
	PrivateKey  string `json:"private_key"` // PEM
	Chain       string `json:"chain"`       // PEM intermediates (optional)
	// AllowUntrusted accepts a certificate browsers will not trust
	// (self-signed or from a private CA).
	AllowUntrusted bool `json:"allow_untrusted"`
}

// CheckedCert is an upload that passed every check.
type CheckedCert struct {
	FullChain string // leaf first, then intermediates
	Key       string
	NotAfter  time.Time
	Hosts     []string // the site's names the certificate covers
	Missing   []string // the site's names it does not cover
	Issuer    string
}

const maxCertPEM = 64 << 10

// CheckCertUpload validates an uploaded certificate for a site: the key
// matches, it is valid now, it covers the site's main name, its key is
// strong enough and, unless allowed otherwise, browsers trust its chain.
// roots nil means the system's trusted roots.
func CheckCertUpload(up CertUpload, site agentproto.SiteSpec, now time.Time, roots *x509.CertPool) (CheckedCert, error) {
	var c CheckedCert
	if len(up.Certificate)+len(up.Chain) > maxCertPEM || len(up.PrivateKey) > maxCertPEM {
		return c, fault.Invalid("the certificate or key is too large")
	}
	certs, chainPEM, err := parseCertChain(up.Certificate, up.Chain)
	if err != nil {
		return c, err
	}
	if err := checkCertKey(chainPEM, up.PrivateKey); err != nil {
		return c, err
	}
	leaf := certs[0]
	if now.Before(leaf.NotBefore) {
		return c, fault.Invalid("the certificate is not valid yet (valid from " + leaf.NotBefore.UTC().Format("2 Jan 2006") + ")")
	}
	if now.After(leaf.NotAfter) {
		return c, fault.Invalid("the certificate expired on " + leaf.NotAfter.UTC().Format("2 Jan 2006"))
	}
	canonical := stack.CanonicalHost(site)
	if leaf.VerifyHostname(canonical) != nil {
		return c, fault.Invalid(fmt.Sprintf("the certificate does not cover %s (it is for %s)", display(canonical), strings.Join(certNames(leaf), ", ")))
	}
	for _, h := range stack.CertHosts(site) {
		if leaf.VerifyHostname(h) == nil {
			c.Hosts = append(c.Hosts, h)
		} else {
			c.Missing = append(c.Missing, h)
		}
	}
	if !up.AllowUntrusted {
		if err := checkTrusted(certs, roots, now, canonical); err != nil {
			return c, err
		}
	}
	c.FullChain = chainPEM
	c.Key = strings.TrimSpace(up.PrivateKey) + "\n"
	c.NotAfter = leaf.NotAfter.UTC()
	c.Issuer = leaf.Issuer.CommonName
	if c.Issuer == "" && len(leaf.Issuer.Organization) > 0 {
		c.Issuer = leaf.Issuer.Organization[0]
	}
	return c, nil
}

// parseCertChain reads the pasted certificates, leaf first, and returns
// them again as clean PEM.
func parseCertChain(sources ...string) ([]*x509.Certificate, string, error) {
	var certs []*x509.Certificate
	var chainPEM strings.Builder
	for _, src := range sources {
		rest := []byte(strings.TrimSpace(src))
		for len(rest) > 0 {
			var b *pem.Block
			b, rest = pem.Decode(rest)
			if b == nil {
				break
			}
			if b.Type != "CERTIFICATE" {
				if strings.Contains(b.Type, "PRIVATE KEY") {
					return nil, "", fault.Invalid("a private key was pasted into a certificate field; put it in the private key field")
				}
				continue
			}
			cert, err := x509.ParseCertificate(b.Bytes)
			if err != nil {
				return nil, "", fault.Invalid("one of the certificates cannot be read")
			}
			certs = append(certs, cert)
			_ = pem.Encode(&chainPEM, b)
		}
	}
	if len(certs) == 0 {
		return nil, "", fault.Invalid("paste the certificate in PEM format (it starts with -----BEGIN CERTIFICATE-----)")
	}
	return certs, chainPEM.String(), nil
}

// checkCertKey checks that the key belongs to the certificate and is one
// browsers accept.
func checkCertKey(chainPEM, keyPEM string) error {
	pair, err := tls.X509KeyPair([]byte(chainPEM), []byte(strings.TrimSpace(keyPEM)))
	if err != nil {
		return fault.Invalid("the private key does not belong to this certificate, or it is not a PEM private key (an encrypted key must be decrypted first)")
	}
	switch k := pair.PrivateKey.(type) {
	case *rsa.PrivateKey:
		if k.N.BitLen() < 2048 {
			return fault.Invalid("the RSA key is shorter than 2048 bits, which browsers refuse")
		}
	case *ecdsa.PrivateKey:
	default:
		return fault.Invalid("use an RSA or ECDSA key; browsers do not accept other key types for websites")
	}
	return nil
}

func checkTrusted(certs []*x509.Certificate, roots *x509.CertPool, now time.Time, host string) error {
	inter := x509.NewCertPool()
	for _, ic := range certs[1:] {
		inter.AddCert(ic)
	}
	if _, err := certs[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: inter, CurrentTime: now, DNSName: host}); err == nil {
		return nil
	}
	msg := "browsers will not trust this certificate"
	if len(certs) == 1 {
		msg += ": add the intermediate (CA bundle) certificates your provider sent with it"
	}
	return fault.Invalid(msg + ". If it is self-signed or from a private CA on purpose, tick the box to install it anyway")
}

func certNames(c *x509.Certificate) []string {
	names := append([]string{}, c.DNSNames...)
	if len(names) == 0 && c.Subject.CommonName != "" {
		names = append(names, c.Subject.CommonName)
	}
	return names
}

// UploadCert installs the owner's own certificate and switches the site to
// HTTPS. It is never renewed automatically.
func (svc *Service) UploadCert(ctx context.Context, id int64, up CertUpload, actorID int64) (jobs.Job, CheckedCert, error) {
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, CheckedCert{}, err
	}
	if site.State != StateActive {
		return jobs.Job{}, CheckedCert{}, fault.Invalid("the site must be set up successfully before it can get a certificate")
	}
	if site.Busy {
		return jobs.Job{}, CheckedCert{}, jobs.ErrBusy
	}
	checked, err := CheckCertUpload(up, site.spec(), svc.now(), nil)
	if err != nil {
		return jobs.Job{}, checked, err
	}
	first := site.SSLExpires.IsZero()
	steps := []jobs.Step{{Name: "Install your certificate and switch on HTTPS", Run: func(ctx context.Context, p *jobs.Progress) error {
		p.Logf("Issued by %s, valid until %s, covers %s", checked.Issuer, checked.NotAfter.Format("2 Jan 2006"), strings.Join(checked.Hosts, ", "))
		if len(checked.Missing) > 0 {
			p.Logf("Not covered: %s", strings.Join(checked.Missing, ", "))
		}
		return svc.installCert(ctx, p, site, checked.FullChain, checked.Key, checked.NotAfter, checked.Hosts, SourceCustom, first)
	}}}
	job, err := svc.jobs.Submit(ctx, "site.ssl", site.target(), "Your certificate for "+site.Display, actorID, steps, func(ctx context.Context, err error) {
		if err != nil {
			svc.setSSL(ctx, id, site.SSLState, err.Error())
		}
	})
	return job, checked, err
}

// installCert puts a certificate in place, records it and re-applies the
// site with HTTPS (and moves WordPress to https).
func (svc *Service) installCert(ctx context.Context, p *jobs.Progress, site Site, certPEM, keyPEM string, notAfter time.Time, hosts []string, source string, first bool) error {
	if err := svc.agent.Call(ctx, agentproto.OpSiteCert, agentproto.SiteCertParams{Slug: site.Slug, CertPEM: certPEM, KeyPEM: keyPEM}, nil); err != nil {
		return err
	}
	force := site.ForceHTTPS || first // new certificates redirect HTTP to HTTPS by default
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = 'active', ssl_expires = ?, ssl_error = '', ssl_hosts = ?, ssl_source = ?, force_https = ? WHERE id = ?`,
		notAfter.Unix(), strings.Join(hosts, " "), source, force, site.ID); err != nil {
		return err
	}
	cur, err := svc.Get(ctx, site.ID)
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
		} else if app, _ := svc.app(ctx, site.ID); app != nil {
			p.Logf("WordPress now uses https://%s", stack.CanonicalHost(cur.spec()))
		}
	}
	return nil
}
