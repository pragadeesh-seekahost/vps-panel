// Package sshkeys validates and normalises SSH public keys.
package sshkeys

import (
	"crypto/rsa"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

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

type Key struct {
	Line        string
	Type        string
	Fingerprint string
	Comment     string
	Bits        int
}

func Parse(text string) (Key, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Key{}, fault.Invalid("paste a public key (it starts with ssh-ed25519, ecdsa-sha2 or ssh-rsa)")
	}
	if strings.Contains(text, "PRIVATE KEY") {
		return Key{}, fault.Invalid("that is a private key; paste the public key (the .pub file) instead and keep the private key secret")
	}
	if strings.ContainsAny(text, "\n\r") {
		return Key{}, fault.Invalid("paste one key at a time")
	}
	pub, comment, options, rest, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil {
		return Key{}, fault.Invalid("this is not a valid SSH public key")
	}
	if len(options) > 0 || len(rest) > 0 {
		return Key{}, fault.Invalid("paste just the key, without options in front of it")
	}
	if !allowedTypes[pub.Type()] {
		return Key{}, fault.Invalid(fmt.Sprintf("%s keys are not accepted; use ed25519, ECDSA or RSA", pub.Type()))
	}
	k := describe(pub, comment)
	if k.Bits > 0 && k.Bits < MinRSABits {
		return Key{}, fault.Invalid(fmt.Sprintf("this RSA key has %d bits; use at least %d (or an ed25519 key)", k.Bits, MinRSABits))
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if k.Comment != "" {
		line += " " + k.Comment
	}
	k.Line = line
	return k, nil
}

// List returns the keys in an authorized_keys file, options and all. Lines that hold no key are
// skipped, as sshd skips them.
func List(data []byte) []Key {
	keys := []Key{}
	for {
		pub, comment, _, rest, err := ssh.ParseAuthorizedKey(data)
		if err != nil {
			return keys
		}
		keys = append(keys, describe(pub, comment))
		data = rest
	}
}

func describe(pub ssh.PublicKey, comment string) Key {
	k := Key{Type: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub), Comment: cleanComment(comment)}
	if ck, ok := pub.(ssh.CryptoPublicKey); ok {
		if rk, ok := ck.CryptoPublicKey().(*rsa.PublicKey); ok {
			k.Bits = rk.N.BitLen()
		}
	}
	return k
}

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
