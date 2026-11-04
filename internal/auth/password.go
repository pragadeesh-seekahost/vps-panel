// Package auth implements the panel's identity primitives and flows:
// password hashing, TOTP, recovery codes, claim, login and sessions.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// argon2id parameters (OWASP: m=64 MiB, t=3, p=2 is comfortably above the minimum).
const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16

	MinPasswordLen = 12
	MaxPasswordLen = 256
)

// hashSlots caps concurrent argon2 hashes so a burst of logins cannot exhaust
// memory (each hash uses 64 MiB).
var hashSlots = make(chan struct{}, 2)

// HashPassword returns a PHC-format argon2id hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := deriveKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the PHC hash.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported password hash")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, errors.New("malformed argon2 parameters")
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	got := deriveKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func deriveKey(password, salt []byte, t, m uint32, p uint8, keyLen uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey(password, salt, t, m, p, keyLen)
}

// dummyHash is verified against when an account does not exist, so the
// response time does not reveal which emails are registered.
var dummyHash, _ = HashPassword("not-a-real-password-just-timing")

// ErrWeakPassword describes why a new password was rejected.
type ErrWeakPassword struct{ Reason string }

func (e *ErrWeakPassword) Error() string { return e.Reason }

// CheckPasswordPolicy applies the length-first policy (NIST SP 800-63B).
func CheckPasswordPolicy(password, email string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case n < MinPasswordLen:
		return &ErrWeakPassword{fmt.Sprintf("Use at least %d characters.", MinPasswordLen)}
	case len(password) > MaxPasswordLen:
		return &ErrWeakPassword{fmt.Sprintf("Use at most %d characters.", MaxPasswordLen)}
	case strings.EqualFold(password, email):
		return &ErrWeakPassword{"Don't use your email address as your password."}
	case isRepetitive(password):
		return &ErrWeakPassword{"That password is too easy to guess."}
	case commonPasswords[strings.ToLower(password)]:
		return &ErrWeakPassword{"That password is too common. Choose another."}
	}
	return nil
}

func isRepetitive(s string) bool {
	distinct := map[rune]bool{}
	for _, r := range s {
		distinct[r] = true
	}
	return len(distinct) < 4
}

// commonPasswords lists frequent passwords that meet the length rule.
var commonPasswords = map[string]bool{
	"password1234": true, "password12345": true, "password123456": true, "123456789012": true,
	"qwertyuiop12": true, "qwertyuiopasdf": true, "iloveyou1234": true, "administrator": true,
	"administrator1": true, "letmein12345": true, "welcome12345": true, "changeme1234": true,
	"passw0rd1234": true, "1q2w3e4r5t6y": true, "1qaz2wsx3edc": true, "abcdefghijkl": true,
	"abc123456789": true, "qwerty123456": true, "trustno11234": true, "superman1234": true,
}
