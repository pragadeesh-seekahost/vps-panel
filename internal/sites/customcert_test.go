package sites

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type testCert struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
	kpem string
}

func makeCert(t *testing.T, cn string, names []string, parent *testCert, ca bool, from, to time.Time) *testCert {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn}, DNSNames: names,
		NotBefore: from, NotAfter: to, BasicConstraintsValid: true, IsCA: ca,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	signer, signKey := tmpl, key
	if parent != nil {
		signer, signKey = parent.cert, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signer, &key.PublicKey, signKey)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	kd, _ := x509.MarshalECPrivateKey(key)
	return &testCert{cert: c, key: key,
		pem:  string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		kpem: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}))}
}

func TestCheckCertUpload(t *testing.T) {
	now := time.Now()
	from, to := now.Add(-time.Hour), now.Add(90*24*time.Hour)
	root := makeCert(t, "Test Root", nil, nil, true, from, to.Add(24*time.Hour))
	inter := makeCert(t, "Test Intermediate", nil, root, true, from, to.Add(time.Hour))
	leaf := makeCert(t, "shop.example", []string{"shop.example", "www.shop.example"}, inter, false, from, to)
	roots := x509.NewCertPool()
	roots.AddCert(root.cert)
	site := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example", Kind: "php", PHP: "8.3", WWW: "apex", Aliases: []string{"alias.example"}}

	c, err := CheckCertUpload(CertUpload{Certificate: leaf.pem, Chain: inter.pem, PrivateKey: leaf.kpem}, site, now, roots)
	if err != nil {
		t.Fatal(err)
	}
	if !c.NotAfter.Equal(leaf.cert.NotAfter.UTC()) || strings.Join(c.Hosts, ",") != "shop.example,www.shop.example" || strings.Join(c.Missing, ",") != "alias.example" {
		t.Fatalf("%+v", c)
	}
	if strings.Count(c.FullChain, "BEGIN CERTIFICATE") != 2 || !strings.HasPrefix(c.FullChain, strings.TrimSpace(leaf.pem)[:40]) || c.Issuer != "Test Intermediate" {
		t.Fatalf("chain: %q issuer %q", c.FullChain[:60], c.Issuer)
	}
	// The chain may come in the certificate field too.
	if _, err := CheckCertUpload(CertUpload{Certificate: leaf.pem + inter.pem, PrivateKey: leaf.kpem}, site, now, roots); err != nil {
		t.Fatal(err)
	}

	other := makeCert(t, "other", []string{"other.example"}, inter, false, from, to)
	expired := makeCert(t, "shop.example", []string{"shop.example"}, inter, false, now.Add(-48*time.Hour), now.Add(-time.Hour))
	future := makeCert(t, "shop.example", []string{"shop.example"}, inter, false, now.Add(time.Hour), to)
	selfSigned := makeCert(t, "shop.example", []string{"*.example", "shop.example"}, nil, false, from, to)
	cases := []struct {
		name string
		up   CertUpload
		want string
	}{
		{"missing intermediate", CertUpload{Certificate: leaf.pem, PrivateKey: leaf.kpem}, "intermediate"},
		{"wrong key", CertUpload{Certificate: leaf.pem, Chain: inter.pem, PrivateKey: other.kpem}, "does not belong"},
		{"other name", CertUpload{Certificate: other.pem, Chain: inter.pem, PrivateKey: other.kpem}, "does not cover shop.example"},
		{"expired", CertUpload{Certificate: expired.pem, Chain: inter.pem, PrivateKey: expired.kpem}, "expired"},
		{"not yet valid", CertUpload{Certificate: future.pem, Chain: inter.pem, PrivateKey: future.kpem}, "not valid yet"},
		{"self-signed", CertUpload{Certificate: selfSigned.pem, PrivateKey: selfSigned.kpem}, "will not trust"},
		{"key in the certificate field", CertUpload{Certificate: leaf.kpem, PrivateKey: leaf.kpem}, "private key was pasted"},
		{"garbage", CertUpload{Certificate: "hello", PrivateKey: "x"}, "PEM format"},
	}
	for _, tc := range cases {
		_, err := CheckCertUpload(tc.up, site, now, roots)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (want %q)", tc.name, err, tc.want)
		}
	}
	// Self-signed on purpose.
	c, err = CheckCertUpload(CertUpload{Certificate: selfSigned.pem, PrivateKey: selfSigned.kpem, AllowUntrusted: true}, site, now, roots)
	if err != nil || len(c.Hosts) != 2 { // shop.example and alias.example match; www.shop.example is two labels below *.example
		t.Fatalf("self-signed allowed: %+v %v", c, err)
	}
}
