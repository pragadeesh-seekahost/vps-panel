package agent

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// A server can install the PHP its Ubuntu release ships, and the versions the extra repository
// (ondrej/php) publishes for that release. A new Ubuntu release can have none there for months, so
// the panel offers only what an install would find. The repository's list is read without adding
// the repository to the server.
const (
	phpOfferKeep  = 6 * time.Hour
	phpOfferRetry = 10 * time.Minute
	phpOfferWait  = 15 * time.Second
	phpOfferMax   = 32 << 20
)

type phpOffer struct {
	mu   sync.Mutex
	pkgs map[string]bool // packages the repository publishes; nil until its list was read
	next time.Time
}

// phpAvailable tells whether PHP v can be installed. While the repository's list cannot be read it
// says yes, and an install reports apt's own answer.
func (w *WebStack) phpAvailable(ctx context.Context, v string) bool {
	if w.OS.PHP.IsNative(v) || w.phpInstalled(v) {
		return true
	}
	pkgs := w.extraPHPPackages(ctx)
	if pkgs == nil {
		return true
	}
	for _, name := range w.OS.PHP.Packages(v) {
		if !pkgs[name] {
			return false
		}
	}
	return true
}

func (w *WebStack) phpUnavailable(v string) error {
	return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "PHP " + v + " is not published for " + w.OS.Name +
		" yet (" + w.OS.PHP.Extra.Name + "); PHP " + w.OS.PHP.Native + " comes with it"}
}

func (w *WebStack) extraPHPPackages(ctx context.Context) map[string]bool {
	o := &w.phpOffer
	o.mu.Lock()
	defer o.mu.Unlock()
	if w.now().Before(o.next) || w.OS.PHP.Extra.Index == "" {
		return o.pkgs
	}
	ctx, cancel := context.WithTimeout(ctx, phpOfferWait)
	defer cancel()
	pkgs, err := w.readPackageIndex(ctx, w.OS.PHP.Extra.IndexURL(w.OS.OS.Codename, runtime.GOARCH))
	if err != nil {
		o.next = w.now().Add(phpOfferRetry)
		return o.pkgs
	}
	o.pkgs, o.next = pkgs, w.now().Add(phpOfferKeep)
	return o.pkgs
}

// readPackageIndex reads the package names from an apt Packages.gz list.
func (w *WebStack) readPackageIndex(ctx context.Context, url string) (map[string]bool, error) {
	body, err := w.fetch(ctx, url, phpOfferMax)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	pkgs := map[string]bool{}
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if name, ok := strings.CutPrefix(sc.Text(), "Package: "); ok {
			pkgs[name] = true
		}
	}
	return pkgs, sc.Err()
}
