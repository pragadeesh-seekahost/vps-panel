package tlsutil

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestEnsureSelfSignedCreatesAndReuses(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	certPath, keyPath, err := EnsureSelfSigned(dir, []string{"localhost", "203.0.113.7"}, now)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := loadLeaf(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaf.IPAddresses) != 1 || leaf.IPAddresses[0].String() != "203.0.113.7" {
		t.Fatalf("IP SANs = %v", leaf.IPAddresses)
	}
	if len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != "localhost" {
		t.Fatalf("DNS SANs = %v", leaf.DNSNames)
	}
	st, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %v, want 0600", st.Mode().Perm())
	}

	fp1, err := Fingerprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := EnsureSelfSigned(dir, []string{"localhost"}, now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	fp2, _ := Fingerprint(certPath)
	if fp1 != fp2 {
		t.Fatal("valid certificate was regenerated")
	}
	if len(strings.Split(fp1, ":")) != 32 {
		t.Fatalf("fingerprint %q is not 32 colon-separated bytes", fp1)
	}
}

func TestEnsureSelfSignedRenewsNearExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	certPath, _, err := EnsureSelfSigned(dir, []string{"localhost"}, now)
	if err != nil {
		t.Fatal(err)
	}
	fp1, _ := Fingerprint(certPath)
	later := now.Add(selfSignedValidity - renewBefore + time.Hour)
	if _, _, err := EnsureSelfSigned(dir, []string{"localhost"}, later); err != nil {
		t.Fatal(err)
	}
	fp2, _ := Fingerprint(certPath)
	if fp1 == fp2 {
		t.Fatal("certificate near expiry was not regenerated")
	}
}
