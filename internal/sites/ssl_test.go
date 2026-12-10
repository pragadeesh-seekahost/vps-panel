package sites

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func unreachableACME(t *testing.T) *ACME {
	t.Helper()
	ca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down for maintenance", http.StatusServiceUnavailable)
	}))
	t.Cleanup(ca.Close)
	a := NewACME(ACMEConfig{DirectoryURL: ca.URL, AccountKeyFile: filepath.Join(t.TempDir(), "account.key"), SkipPreflight: true})
	a.retryUnit = time.Millisecond
	return a
}

func TestRenewalPicksDueLetsEncryptCertificates(t *testing.T) {
	svc, _, r := newService(t)
	svc.acme = unreachableACME(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }

	sites := []struct {
		domain, state, source string
		expiresIn             time.Duration
		renew                 bool
	}{
		{"due.example.com", StateActive, SourceLetsEncrypt, 29 * 24 * time.Hour, true},
		{"expired.example.com", StateActive, SourceLetsEncrypt, -2 * 24 * time.Hour, true},
		{"broken.example.com", StateError, SourceLetsEncrypt, 5 * 24 * time.Hour, true},
		{"fresh.example.com", StateActive, SourceLetsEncrypt, 31 * 24 * time.Hour, false},
		{"custom.example.com", StateActive, SourceCustom, 5 * 24 * time.Hour, false},
		{"plain.example.com", StateActive, "", 0, false},
	}
	want := map[int64]bool{}
	for _, s := range sites {
		site, _, err := svc.Create(ctx, CreateRequest{Domain: s.domain, Kind: "static", WWW: "apex"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		var expires int64
		state := "none"
		if s.expiresIn != 0 {
			expires, state = now.Add(s.expiresIn).Unix(), SSLActive
		}
		if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET state = ?, ssl_state = ?, ssl_expires = ?, ssl_source = ?, ssl_hosts = ?, force_https = 1 WHERE id = ?`,
			s.state, state, expires, s.source, s.domain, site.ID); err != nil {
			t.Fatal(err)
		}
		want[site.ID] = s.renew
	}

	if err := svc.RenewDue(ctx); err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	go func() { r.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(20 * time.Second):
		t.Fatal("renewals still running while the certificate authority is down: the sites stay locked until the job times out")
	}

	renewed := map[string]bool{}
	jobList, err := r.ListKind(ctx, "site.ssl", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobList {
		if renewed[j.Target] {
			t.Errorf("%s renewed twice in one round", j.Target)
		}
		renewed[j.Target] = true
	}
	for _, s := range sites {
		site := findDomain(t, svc, s.domain)
		if renewed[site.target()] != want[site.ID] {
			t.Errorf("%s: renewal started = %v, want %v", s.domain, renewed[site.target()], want[site.ID])
		}
		if !want[site.ID] {
			continue
		}
		wantSSL := SSLActive
		if s.expiresIn < 0 {
			wantSSL = SSLError
		}
		if site.SSLState != wantSSL || !strings.Contains(site.SSLError, "certificate authority") {
			t.Errorf("%s after a failed renewal: ssl %q, error %q; want %q with the reason", s.domain, site.SSLState, site.SSLError, wantSSL)
		}
		if site.State != s.state || !site.ForceHTTPS || !site.spec().TLS {
			t.Errorf("%s: a failed renewal changed the site: state %q, force https %v, tls %v", s.domain, site.State, site.ForceHTTPS, site.spec().TLS)
		}
	}
}

func findDomain(t *testing.T, svc *Service, domain string) Site {
	t.Helper()
	list, err := svc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(s Site) bool { return s.Domain == domain })
	if i < 0 {
		t.Fatalf("%s not found", domain)
	}
	return list[i]
}

func TestCertificateErrorKeepsWholeLetters(t *testing.T) {
	svc, _, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "example.com", Kind: "static", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	svc.setSSL(ctx, site.ID, SSLError, "x"+strings.Repeat("ü", 600))
	got, _ := svc.Get(ctx, site.ID)
	if !utf8.ValidString(got.SSLError) || len(got.SSLError) > 1000 || !strings.HasPrefix(got.SSLError, "xü") {
		t.Errorf("stored error: %d bytes, valid UTF-8 %v", len(got.SSLError), utf8.ValidString(got.SSLError))
	}
}
