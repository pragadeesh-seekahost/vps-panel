package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

type siteCertParams agentproto.SiteCertParams

func (p siteCertParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if len(p.CertPEM) == 0 || len(p.KeyPEM) == 0 {
		return errors.New("certificate and key are required")
	}
	return nil
}

// parseCert checks that the chain and key belong together and returns the
// leaf certificate.
func parseCert(certPEM, keyPEM string) (*x509.Certificate, error) {
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate and key do not match or are not valid PEM"}
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate cannot be read"}
	}
	if time.Now().After(leaf.NotAfter) {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate has expired"}
	}
	if b, _ := pem.Decode([]byte(keyPEM)); b == nil || !strings.HasSuffix(b.Type, "PRIVATE KEY") {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the key is not a PEM private key"}
	}
	return leaf, nil
}

type SiteCertResult struct {
	NotAfter int64 `json:"not_after"`
}

// InstallCert stores a site's certificate (root-only) and reloads Nginx if
// the site already uses it.
func (w *WebStack) InstallCert(ctx context.Context, p agentproto.SiteCertParams) (SiteCertResult, error) {
	leaf, err := parseCert(p.CertPEM, p.KeyPEM)
	if err != nil {
		return SiteCertResult{}, err
	}
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	if err := os.MkdirAll(w.path(filepath.Dir(stack.CertDir)), 0o755); err != nil {
		return SiteCertResult{}, err
	}
	if _, err := ensureDir(w.path(stack.CertDir), w.rootUID, -1, 0o700); err != nil {
		return SiteCertResult{}, err
	}
	if _, err := ensureDir(w.path(filepath.Join(stack.CertDir, p.Slug)), w.rootUID, -1, 0o700); err != nil {
		return SiteCertResult{}, err
	}
	txn := &fileTxn{root: w.Root}
	if _, err := txn.Write(stack.CertFile(p.Slug), []byte(p.CertPEM), 0o644); err != nil {
		_ = txn.Rollback()
		return SiteCertResult{}, err
	}
	if _, err := txn.Write(stack.KeyFile(p.Slug), []byte(p.KeyPEM), 0o600); err != nil {
		_ = txn.Rollback()
		return SiteCertResult{}, err
	}
	if vhost, err := os.ReadFile(w.path(stack.VhostFile(p.Slug))); err == nil && strings.Contains(string(vhost), stack.CertFile(p.Slug)) {
		if err := w.nginxTest(ctx); err != nil {
			_ = txn.Rollback()
			return SiteCertResult{}, err
		}
		if err := w.reload(ctx, w.OS.Services.WebServer); err != nil {
			return SiteCertResult{}, err
		}
	}
	return SiteCertResult{NotAfter: leaf.NotAfter.Unix()}, nil
}

type acmePutParams agentproto.ACMEPutParams

func (p acmePutParams) Validate() error {
	if !acmeTokenRe.MatchString(p.Token) || !acmeKeyAuthRe.MatchString(p.KeyAuth) {
		return errors.New("malformed ACME challenge")
	}
	return nil
}

type acmeClearParams agentproto.ACMEClearParams

func (p acmeClearParams) Validate() error {
	if !acmeTokenRe.MatchString(p.Token) {
		return errors.New("malformed ACME token")
	}
	return nil
}

func (w *WebStack) challengePath(token string) string {
	return w.path(filepath.Join(stack.ACMERoot, ".well-known", "acme-challenge", token))
}
