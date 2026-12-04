package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Everything the agent downloads (Node.js, phpMyAdmin, restic, WP-CLI) is
// pinned and checked against a known checksum by the caller; download only
// fetches it, and tries again when the network or the server has a bad
// moment, which on a fleet of servers happens every day.

// downloadBackoff is the wait before each retry; its length bounds the
// number of attempts (one more than retries).
var downloadBackoff = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}

// errPermanent marks a failure retrying will not fix (404, 403, too large).
type errPermanent struct{ error }

func (e errPermanent) Unwrap() error { return e.error }

// download fetches url (at most max bytes, each attempt within timeout),
// retrying network errors, timeouts, 5xx and 429 answers.
func (w *WebStack) fetch(ctx context.Context, url string, max int64) ([]byte, error) {
	if w.Fetch != nil {
		return w.Fetch(ctx, url)
	}
	return download(ctx, url, max, 10*time.Minute)
}

func download(ctx context.Context, url string, max int64, timeout time.Duration) ([]byte, error) {
	var lastErr error
	for attempt := 0; ; attempt++ {
		body, err := downloadOnce(ctx, url, max, timeout)
		if err == nil {
			return body, nil
		}
		lastErr = err
		var perm errPermanent
		if errors.As(err, &perm) || ctx.Err() != nil || attempt >= len(downloadBackoff) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("downloading %s: %w", url, lastErr)
		case <-time.After(downloadBackoff[attempt]):
		}
	}
	return nil, fmt.Errorf("downloading %s: %w", url, lastErr)
}

func downloadOnce(ctx context.Context, url string, max int64, timeout time.Duration) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errPermanent{err}
	}
	req.Header.Set("User-Agent", "skpanel")
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	default:
		return nil, errPermanent{fmt.Errorf("HTTP %d", resp.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err // cut off mid-way: worth another try
	}
	if int64(len(body)) > max {
		return nil, errPermanent{fmt.Errorf("larger than the expected %d bytes", max)}
	}
	return body, nil
}
