package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// redirects sets a site's redirects through the panel and checks what Nginx
// answers: exact paths with and without the slash, 301 and 302, the
// visitor's query kept, decoded paths, refused input, and clearing.

// headSite asks for a page over HTTPS without following redirects.
func headSite(host, path string) (int, string) {
	cl := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}, //nolint:gosec // local test CA
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get("https://" + host + path)
	expect(err == nil, "GET https://%s%s: %v", host, path, err)
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

func setRedirects(c *client, id int64, rs []map[string]any) (int, string) {
	var r struct {
		Job job `json:"job"`
	}
	code, raw, err := c.send("PUT", fmt.Sprintf("/api/v1/sites/%d/redirects", id), map[string]any{"redirects": rs}, &r)
	expect(err == nil, "set redirects: %v", err)
	if code == 202 {
		j := waitJob(c, r.Job.ID, 5*time.Minute)
		expect(j.State == "succeeded", "redirects job:\n%s", j.Log)
	}
	return code, string(raw)
}

func redirects(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	code, body := setRedirects(c, s.ID, []map[string]any{
		{"from": "/ci-old", "to": "/ci-new", "code": 301},
		{"from": "/ci-away/", "to": "https://example.org/landing?x=1", "code": 302},
		{"from": "/ci-caf%C3%A9", "to": "/ci-menu"},
	})
	expect(code == 202, "set redirects: %d %s", code, body)

	for path, want := range map[string]struct {
		code int
		loc  string
	}{
		"/ci-old?a=b":   {301, "/ci-new?a=b"},
		"/ci-old/":      {301, "/ci-new"},
		"/ci-away":      {302, "https://example.org/landing?x=1"},
		"/ci-away/?y=2": {302, "https://example.org/landing?x=1"},
		"/ci-caf%C3%A9": {301, "/ci-menu"},
	} {
		got, loc := headSite(domain, path)
		expect(got == want.code && strings.HasSuffix(loc, want.loc), "%s answered %d %q, want %d ...%s", path, got, loc, want.code, want.loc)
	}
	// Only the exact path: a longer one is the site's own page.
	got, loc := headSite(domain, "/ci-old-other")
	expect(!strings.Contains(loc, "/ci-new"), "a longer path was redirected: %d %s", got, loc)
	conf, err := os.ReadFile("/etc/nginx/skpanel/sites/" + s.Slug + ".conf")
	expect(err == nil && strings.Contains(string(conf), `location = "/ci-old"`), "the site's Nginx config lacks the redirect: %v", err)

	redirectsStored(c, s)
	unsafeRedirectsRefused(c, s, domain)

	// Cleared: the paths are the site's own again.
	code, body = setRedirects(c, s.ID, []map[string]any{})
	expect(code == 202, "clear redirects: %d %s", code, body)
	got, loc = headSite(domain, "/ci-old")
	expect(!strings.Contains(loc, "/ci-new"), "a cleared redirect still answers: %d %s", got, loc)
	code, body = fetchSite(domain, "/")
	expect(code == 200 && strings.Contains(body, "CI shop"), "the site after redirects: %d", code)

	fmt.Println("ok: redirects (301 and 302, with and without the slash, query kept, decoded paths) answered by Nginx; unsafe input refused; cleared")
	return nil
}

// redirectsStored: the API keeps the rules as entered, paths decoded.
func redirectsStored(c *client, s site) {
	var cur struct {
		Site struct {
			Redirects []struct {
				From string `json:"from"`
				To   string `json:"to"`
				Code int    `json:"code"`
			} `json:"redirects"`
		} `json:"site"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d", s.ID), nil, &cur)
	expect(err == nil && code == 200 && len(cur.Site.Redirects) == 3 && cur.Site.Redirects[2].From == "/ci-café" && cur.Site.Redirects[2].Code == 301,
		"stored redirects: %d %v %+v", code, err, cur.Site.Redirects)

}

// unsafeRedirectsRefused: input that could change the config is refused and
// nothing changes.
func unsafeRedirectsRefused(c *client, s site, domain string) {
	for _, bad := range []map[string]any{
		{"from": "/x", "to": `/y"; return 200 "owned`, "code": 301},
		{"from": "/x", "to": "/y$request_uri", "code": 301},
		{"from": `/x"; return 200 "owned`, "to": "/y", "code": 301},
		{"from": "/x", "to": "/y{ }", "code": 301},
		{"from": "/.well-known/acme-challenge/t", "to": "/y", "code": 301},
	} {
		code, body := setRedirects(c, s.ID, []map[string]any{bad})
		expect(code == 422, "refused input %v: %d %s", bad, code, body)
	}
	got, loc := headSite(domain, "/ci-old")
	expect(got == 301 && strings.HasSuffix(loc, "/ci-new"), "a refused change touched the redirects: %d %s", got, loc)

}
