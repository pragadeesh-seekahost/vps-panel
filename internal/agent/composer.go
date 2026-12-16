package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Composer comes with PHP, for website terminals and cron jobs; it runs with the website's own PHP.
// Pinned, and checked against the SHA-256 published on getcomposer.org before it is ever used.
const ComposerVersion = "2.11.4"

type pinnedDownload struct{ Version, URL, SHA256 string }

// A variable so tests can pin a release of their own.
var composerRelease = pinnedDownload{
	Version: ComposerVersion,
	URL:     "https://github.com/composer/composer/releases/download/" + ComposerVersion + "/composer.phar",
	SHA256:  "564e8ef1c09f08d3e3244b652e61379ee5153a8ea014debce0490ac9f81ec8de",
}

const composerMaxSize = 16 << 20

func composerPath() string { return wpcliDir + "/composer-" + composerRelease.Version + ".phar" }

func composerCommand() []byte {
	return []byte("#!/bin/sh\n# Managed by skpanel: Composer for website terminals and cron jobs.\nexec php " + composerPath() + " \"$@\"\n")
}

// ensureComposer puts the pinned Composer and its command in place, and removes other versions.
func (w *WebStack) ensureComposer(ctx context.Context) (bool, error) {
	changed := false
	phar := w.path(composerPath())
	if b, err := os.ReadFile(phar); err != nil || sha256Hex(b) != composerRelease.SHA256 {
		body, err := w.fetch(ctx, composerRelease.URL, composerMaxSize)
		if err != nil {
			return false, &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading Composer failed: " + err.Error()}
		}
		if sha256Hex(body) != composerRelease.SHA256 {
			return false, &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded Composer did not match its published checksum, so it was not used"}
		}
		if err := atomicfile.Write(phar, body, 0o644); err != nil {
			return false, err
		}
		changed = true
	}
	cmd := w.path(stack.ToolsBinDir + "/composer")
	if cur, err := os.ReadFile(cmd); err != nil || string(cur) != string(composerCommand()) {
		if err := atomicfile.Write(cmd, composerCommand(), 0o755); err != nil {
			return false, err
		}
		changed = true
	}
	old, _ := filepath.Glob(w.path(wpcliDir + "/composer-*.phar"))
	for _, p := range old {
		if p != phar {
			_ = os.Remove(p)
		}
	}
	return changed, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
