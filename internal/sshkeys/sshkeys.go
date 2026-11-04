// Package sshkeys validates and normalises SSH public keys for a site's
// authorized_keys file.
package sshkeys

import (
	"crypto/rsa"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Invalid is a validation message for the person pasting the key.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// MinRSABits is the smallest RSA key accepted.
const MinRSABits = 2048

var allowedTypes = map[string]bool{
	ssh.KeyAlgoED25519:    true,
	ssh.KeyAlgoECDSA256:   true,
	ssh.KeyAlgoECDSA384:   true,
	ssh.KeyAlgoECDSA521:   true,
	ssh.KeyAlgoSKED25519:  true,
	ssh.KeyAlgoSKECDSA256: true,
	ssh.KeyAlgoRSA:        true,
}

// Key is a parsed public key.
type Key struct {
	Line        string // "type base64 comment", safe for authorized_keys
	Type        string
	Fingerprint string // SHA256:...
	Comment     string
	Bits        int
}

// Parse accepts one public key as found in id_ed25519.pub or an
// authorized_keys line. Options in front of the key are not accepted: the
// panel sets the options itself.
func Parse(text string) (Key, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Key{}, Invalid("paste a public key (it starts with ssh-ed25519, ecdsa-sha2 or ssh-rsa)")
	}
	if strings.Contains(text, "PRIVATE KEY") {
		return Key{}, Invalid("that is a private key; paste the public key (the .pub file) instead and keep the private key secret")
	}
	if strings.ContainsAny(text, "\n\r") {
		return Key{}, Invalid("paste one key at a time")
	}
	pub, comment, options, rest, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil {
		return Key{}, Invalid("this is not a valid SSH public key")
	}
	if len(options) > 0 || len(rest) > 0 {
		return Key{}, Invalid("paste just the key, without options in front of it")
	}
	if !allowedTypes[pub.Type()] {
		return Key{}, Invalid(fmt.Sprintf("%s keys are not accepted; use ed25519, ECDSA or RSA", pub.Type()))
	}
	k := Key{Type: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub), Comment: cleanComment(comment)}
	if ck, ok := pub.(ssh.CryptoPublicKey); ok {
		if rk, ok := ck.CryptoPublicKey().(*rsa.PublicKey); ok {
			k.Bits = rk.N.BitLen()
			if k.Bits < MinRSABits {
				return Key{}, Invalid(fmt.Sprintf("this RSA key has %d bits; use at least %d (or an ed25519 key)", k.Bits, MinRSABits))
			}
		}
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if k.Comment != "" {
		line += " " + k.Comment
	}
	k.Line = line
	return k, nil
}

// cleanComment keeps a comment printable and short.
func cleanComment(c string) string {
	var b strings.Builder
	for _, r := range c {
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
		}
		if b.Len() >= 100 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
