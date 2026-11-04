package secretbox

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "secret.key")
	b1, err := LoadOrCreate(p)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", st.Mode().Perm())
	}
	ct, err := b1.Seal([]byte("JBSWY3DPEHPK3PXP"), []byte("totp:user:1"))
	if err != nil {
		t.Fatal(err)
	}
	b2, err := LoadOrCreate(p)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := b2.Open(ct, []byte("totp:user:1"))
	if err != nil || !bytes.Equal(pt, []byte("JBSWY3DPEHPK3PXP")) {
		t.Fatalf("round trip: %q %v", pt, err)
	}
	if _, err := b2.Open(ct, []byte("totp:user:2")); err == nil {
		t.Fatal("ciphertext opened under a different context")
	}
	ct[len(ct)-1] ^= 1
	if _, err := b2.Open(ct, []byte("totp:user:1")); err == nil {
		t.Fatal("tampered ciphertext opened")
	}
}

func TestRejectsWrongSizeKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "secret.key")
	os.WriteFile(p, []byte("short"), 0o600)
	if _, err := LoadOrCreate(p); err == nil {
		t.Fatal("short key accepted")
	}
}
