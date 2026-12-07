// Package auth handles accounts, passwords, two-step login, sessions and the claim.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16

	MinPasswordLen = 12
	MaxPasswordLen = 256
)

// Each argon2 hash takes 64 MiB: a burst of logins must not exhaust memory.
var hashSlots = make(chan struct{}, 2)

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
	defer func() {
		<-hashSlots
		// Go keeps freed memory for minutes; a few logins would hold 200 MB on a small VPS.
		if len(hashSlots) == 0 {
			go debug.FreeOSMemory()
		}
	}()
	return argon2.IDKey(password, salt, t, m, p, keyLen)
}

// Checked when an account does not exist, so the response time does not reveal registered emails.
var dummyHash = sync.OnceValue(func() string {
	h, _ := HashPassword("not-a-real-password-just-timing")
	return h
})

type ErrWeakPassword struct{ Reason string }

func (e *ErrWeakPassword) Error() string { return e.Reason }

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
	case isCommonPassword(password):
		return &ErrWeakPassword{"That password appears in lists of leaked passwords. Choose another."}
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
