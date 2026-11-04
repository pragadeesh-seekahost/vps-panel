package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// newToken returns a random URL-safe token with n bytes of entropy.
func newToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on Linux
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Human-friendly codes (claim token, recovery codes) avoid look-alike characters.
const humanAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// newHumanCode returns groups of random characters joined by dashes,
// e.g. "k7mq-2wza-x9fp".
func newHumanCode(groups, size int) string {
	b := make([]byte, groups*size)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	var sb strings.Builder
	for i := range b {
		if i > 0 && i%size == 0 {
			sb.WriteByte('-')
		}
		// 256 % 31 introduces a negligible bias for these lengths.
		sb.WriteByte(humanAlphabet[int(b[i])%len(humanAlphabet)])
	}
	return sb.String()
}

// normalizeCode lowercases and strips spaces and dashes so codes can be typed
// loosely.
func normalizeCode(s string) string {
	s = strings.ToLower(s)
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
