package sites

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// LetsEncrypt is the production ACME directory.
const LetsEncrypt = "https://acme-v02.api.letsencrypt.org/directory"

type ACMEConfig struct {
	DirectoryURL   string // default LetsEncrypt
	AccountKeyFile string // created on first use, mode 0600
	// HTTPClient talks to the ACME server (tests trust a private CA).
	HTTPClient *http.Client
	// SkipPreflight turns off the DNS and HTTP reachability check (tests
	// against a local CA with made-up domains).
	SkipPreflight bool
}

// ACME obtains certificates with the HTTP-01 challenge. Challenge files are
// published through the agent into the shared webroot every vhost serves.
type ACME struct {
	cfg ACMEConfig

	mu     sync.Mutex
	client *acme.Client

	// lookup and probe are replaced in tests.
	lookup func(ctx context.Context, host string) ([]string, error)
	probe  func(ctx context.Context, url string) (string, error)
}

func NewACME(cfg ACMEConfig) *ACME {
	if cfg.DirectoryURL == "" {
		cfg.DirectoryURL = LetsEncrypt
	}
	return &ACME{cfg: cfg, lookup: net.DefaultResolver.LookupHost, probe: httpProbe}
}

func httpProbe(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(b), nil
}

func (a *ACME) accountKey() (crypto.Signer, error) {
	if b, err := os.ReadFile(a.cfg.AccountKeyFile); err == nil {
		blk, _ := pem.Decode(b)
		if blk == nil {
			return nil, errors.New("ACME account key is not PEM")
		}
		return x509.ParseECPrivateKey(blk.Bytes)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(a.cfg.AccountKeyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := pem.Encode(f, &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}); err != nil {
		return nil, err
	}
	return key, f.Sync()
}

func (a *ACME) acmeClient(ctx context.Context) (*acme.Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	key, err := a.accountKey()
	if err != nil {
		return nil, fmt.Errorf("ACME account key: %w", err)
	}
	c := &acme.Client{Key: key, DirectoryURL: a.cfg.DirectoryURL, HTTPClient: a.cfg.HTTPClient, UserAgent: "skpanel"}
	if _, err := c.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return nil, fmt.Errorf("registering with the certificate authority: %w", err)
	}
	a.client = c
	return c, nil
}

// Preflight checks each host resolves and that this server's Nginx answers
// for it over HTTP, exactly as the certificate authority will check. It
// returns the hosts that passed and a message per failed host.
func (a *ACME) Preflight(ctx context.Context, ag Agent, hosts []string) (ok []string, failed map[string]string) {
	failed = map[string]string{}
	if a.cfg.SkipPreflight {
		return hosts, failed
	}
	token := randomToken()
	keyAuth := token + "." + randomToken()
	if err := ag.Call(ctx, agentproto.OpACMEPut, agentproto.ACMEPutParams{Token: token, KeyAuth: keyAuth}, nil); err != nil {
		for _, h := range hosts {
			failed[h] = "could not prepare the check: " + err.Error()
		}
		return nil, failed
	}
	defer func() {
		_ = ag.Call(context.WithoutCancel(ctx), agentproto.OpACMEClear, agentproto.ACMEClearParams{Token: token}, nil)
	}()
	for _, h := range hosts {
		addrs, err := a.lookup(ctx, h)
		if err != nil || len(addrs) == 0 {
			failed[h] = "has no DNS record (add an A record pointing to this server)"
			continue
		}
		body, err := a.probe(ctx, "http://"+h+"/.well-known/acme-challenge/"+token)
		if err != nil || strings.TrimSpace(body) != keyAuth {
			failed[h] = fmt.Sprintf("points to %s, but this server did not answer for it", strings.Join(addrs, ", "))
			continue
		}
		ok = append(ok, h)
	}
	return ok, failed
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Obtain orders a certificate for hosts and returns the PEM chain, the PEM
// key and the expiry.
func (a *ACME) Obtain(ctx context.Context, ag Agent, hosts []string, logf func(string, ...any)) (string, string, time.Time, error) {
	c, err := a.acmeClient(ctx)
	if err != nil {
		return "", "", time.Time{}, err
	}
	order, err := c.AuthorizeOrder(ctx, acme.DomainIDs(hosts...))
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("creating the order: %w", acmeMessage(err))
	}
	var tokens []string
	defer func() {
		for _, t := range tokens {
			_ = ag.Call(context.WithoutCancel(ctx), agentproto.OpACMEClear, agentproto.ACMEClearParams{Token: t}, nil)
		}
	}()
	for _, u := range order.AuthzURLs {
		z, err := c.GetAuthorization(ctx, u)
		if err != nil {
			return "", "", time.Time{}, acmeMessage(err)
		}
		if z.Status == acme.StatusValid {
			continue
		}
		var chal *acme.Challenge
		for _, ch := range z.Challenges {
			if ch.Type == "http-01" {
				chal = ch
			}
		}
		if chal == nil {
			return "", "", time.Time{}, fmt.Errorf("%s: the certificate authority offered no HTTP challenge", z.Identifier.Value)
		}
		keyAuth, err := c.HTTP01ChallengeResponse(chal.Token)
		if err != nil {
			return "", "", time.Time{}, err
		}
		if err := ag.Call(ctx, agentproto.OpACMEPut, agentproto.ACMEPutParams{Token: chal.Token, KeyAuth: keyAuth}, nil); err != nil {
			return "", "", time.Time{}, err
		}
		tokens = append(tokens, chal.Token)
		if _, err := c.Accept(ctx, chal); err != nil {
			return "", "", time.Time{}, acmeMessage(err)
		}
		logf("Waiting for Let's Encrypt to check %s", z.Identifier.Value)
		if _, err := c.WaitAuthorization(ctx, z.URI); err != nil {
			return "", "", time.Time{}, fmt.Errorf("%s: %w", z.Identifier.Value, acmeMessage(err))
		}
	}
	if order, err = c.WaitOrder(ctx, order.URI); err != nil {
		return "", "", time.Time{}, acmeMessage(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", time.Time{}, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: hosts[0]}, DNSNames: hosts}, key)
	if err != nil {
		return "", "", time.Time{}, err
	}
	ders, _, err := c.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("issuing the certificate: %w", acmeMessage(err))
	}
	var chain strings.Builder
	for _, d := range ders {
		_ = pem.Encode(&chain, &pem.Block{Type: "CERTIFICATE", Bytes: d})
	}
	leaf, err := x509.ParseCertificate(ders[0])
	if err != nil {
		return "", "", time.Time{}, err
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", time.Time{}, err
	}
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder}))
	return chain.String(), keyPEM, leaf.NotAfter, nil
}

// acmeMessage pulls the human-readable detail out of ACME errors.
func acmeMessage(err error) error {
	var ae *acme.Error
	if errors.As(err, &ae) && ae.Detail != "" {
		return errors.New(ae.Detail)
	}
	var ze *acme.OrderError
	if errors.As(err, &ze) {
		return fmt.Errorf("the order failed (%s)", ze.Status)
	}
	var az *acme.AuthorizationError
	if errors.As(err, &az) {
		var msgs []string
		for _, e := range az.Errors {
			msgs = append(msgs, acmeMessage(e).Error())
		}
		if len(msgs) > 0 {
			return errors.New(strings.Join(msgs, "; "))
		}
	}
	return err
}
