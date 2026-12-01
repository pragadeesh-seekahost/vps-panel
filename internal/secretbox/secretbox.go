// Package secretbox encrypts small secrets at rest (TOTP seeds, and later
// SMTP, S3 and backup passwords) with a per-server key.
package secretbox

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"

	"golang.org/x/crypto/chacha20poly1305"
)

const keySize = chacha20poly1305.KeySize

type Box struct {
	key []byte
}

// LoadOrCreate reads the 32-byte key at path, creating it (mode 0600) if it
// does not exist yet.
func LoadOrCreate(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, keySize)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(key); err != nil {
			f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		return &Box{key: key}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("secret key %s: want %d bytes, got %d", path, keySize, len(key))
	}
	// A key copied back by hand (from a backup, another server) may have
	// come with wider permissions: only its owner may read it. Best effort:
	// a key the panel does not own is left to the administrator.
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 {
		_ = os.Chmod(path, 0o600)
	}
	return &Box{key: key}, nil
}

// New returns a Box for an in-memory key (tests).
func New(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("want %d-byte key", keySize)
	}
	return &Box{key: key}, nil
}

// Seal encrypts plaintext; aad binds the ciphertext to its context (for
// example "totp:user:3") so it cannot be moved to another row.
func (b *Box) Seal(plaintext, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(b.key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plaintext)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plaintext, aad), nil
}

func (b *Box) Open(ciphertext, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(b.key)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < aead.NonceSize()+aead.Overhead() {
		return nil, errors.New("secretbox: ciphertext too short")
	}
	nonce, ct := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	return aead.Open(nil, nonce, ct, aad)
}
