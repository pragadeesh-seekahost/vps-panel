package auth

import (
	"fmt"
	"os"
	"sync"
	"time"
)

type AuthLog struct {
	mu   sync.Mutex
	path string
}

func NewAuthLog(path string) *AuthLog { return &AuthLog{path: path} }

func (a *AuthLog) Failure(ip, user, reason string) {
	if a == nil || a.path == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := os.OpenFile(a.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s skpanel: authentication failure; rhost=%s user=%q reason=%s\n",
		time.Now().UTC().Format(time.RFC3339), ip, user, reason)
}
