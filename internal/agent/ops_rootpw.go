package agent

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/GehirnInc/crypt/sha256_crypt"
	"github.com/GehirnInc/crypt/sha512_crypt"
	"github.com/openwall/yescrypt-go"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// RootPassword verifies a candidate against root's entry in /etc/shadow, so
// an owner can claim the panel with the root password from their welcome
// email. It never returns or logs the hash or the candidate.
type RootPassword struct {
	ShadowPath string // default /etc/shadow

	// Calls are serialised and spaced out, on top of the API's own
	// per-client limits, so the agent cannot be used as a fast oracle.
	mu       sync.Mutex
	last     time.Time
	minDelay time.Duration
}

const maxRootPasswordLen = 1024

func (r *RootPassword) shadowHash() (string, error) {
	path := r.ShadowPath
	if path == "" {
		path = "/etc/shadow"
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) >= 2 && fields[0] == "root" {
			return fields[1], nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New("no root entry in shadow file")
}

// usable reports whether the hash is a password we can check: not locked
// ("!", "*"), not empty, and in a supported scheme.
func usable(hash string) bool {
	switch {
	case hash == "" || strings.HasPrefix(hash, "!") || strings.HasPrefix(hash, "*"):
		return false
	case strings.HasPrefix(hash, "$y$"), strings.HasPrefix(hash, "$6$"), strings.HasPrefix(hash, "$5$"):
		return true
	}
	return false
}

func checkHash(hash, password string) bool {
	switch {
	case strings.HasPrefix(hash, "$y$"):
		got, err := yescrypt.Hash([]byte(password), []byte(hash))
		return err == nil && subtle.ConstantTimeCompare(got, []byte(hash)) == 1
	case strings.HasPrefix(hash, "$6$"):
		return sha512_crypt.New().Verify(hash, []byte(password)) == nil
	case strings.HasPrefix(hash, "$5$"):
		return sha256_crypt.New().Verify(hash, []byte(password)) == nil
	}
	return false
}

func (r *RootPassword) Status() (agentproto.RootPasswordStatus, error) {
	hash, err := r.shadowHash()
	if err != nil {
		return agentproto.RootPasswordStatus{}, err
	}
	return agentproto.RootPasswordStatus{Available: usable(hash)}, nil
}

func (r *RootPassword) Verify(ctx context.Context, password string) (agentproto.RootPasswordVerifyResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if wait := r.minDelay - time.Since(r.last); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return agentproto.RootPasswordVerifyResult{}, ctx.Err()
		}
	}
	defer func() { r.last = time.Now() }()
	hash, err := r.shadowHash()
	if err != nil {
		return agentproto.RootPasswordVerifyResult{}, err
	}
	if !usable(hash) {
		return agentproto.RootPasswordVerifyResult{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "root has no password that can be checked"}
	}
	return agentproto.RootPasswordVerifyResult{Valid: checkHash(hash, password)}, nil
}

type rootPasswordParams agentproto.RootPasswordVerifyParams

func (p rootPasswordParams) Validate() error {
	if p.Password == "" || len(p.Password) > maxRootPasswordLen || strings.ContainsAny(p.Password, "\x00\n") {
		return errors.New("password must be 1-1024 characters without NUL or newline")
	}
	return nil
}

func registerRootPasswordOps(s *Server, rp *RootPassword) {
	if rp.minDelay == 0 {
		rp.minDelay = time.Second
	}
	s.Register(Op{
		Name: agentproto.OpRootPasswordStatus,
		Handle: Typed(func(context.Context, NoParams) (agentproto.RootPasswordStatus, error) {
			return rp.Status()
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpRootPasswordVerify,
		Timeout: time.Minute,
		Handle: Typed(func(ctx context.Context, p rootPasswordParams) (agentproto.RootPasswordVerifyResult, error) {
			return rp.Verify(ctx, p.Password)
		}),
	})
}
