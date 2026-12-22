package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

var phpVersions = []string{"8.1", "8.2", "8.3", "8.4", "8.5"}

func phpDomain(v, base string) string {
	return "php" + strings.ReplaceAll(v, ".", "") + "." + base
}

// Every PHP version the panel offers, whether from Ubuntu or from the ondrej/php packages, serves
// a site over HTTP and HTTPS and runs WordPress, and a site can move from one version to another.
func phpMatrix(c *client, base string) error {
	installEveryPHP(c)
	for _, v := range phpVersions {
		domain := phpDomain(v, base)
		runJob(c, "POST", "/api/v1/sites", map[string]any{"domain": domain, "kind": "php", "php": v, "www": "off"})
		s := findSite(c, domain)
		writeSiteFile(c, s.ID, "public/v.php", "<?php echo 'php=' . PHP_MAJOR_VERSION . '.' . PHP_MINOR_VERSION;")
		expectPage("http://"+domain+"/v.php", "php="+v)
		if err := siteSSL(c, domain); err != nil {
			return err
		}
		expectPage("https://"+domain+"/v.php", "php="+v)
		expectRedirect("http://"+domain+"/v.php", "https://"+domain+"/v.php")
		fmt.Printf("ok: PHP %s site over HTTP and HTTPS\n", v)
	}

	expectUnknownNameRefused("nobody." + base)

	newest := findSite(c, phpDomain("8.4", base))
	st := installWordPress(c, fmt.Sprintf("/api/v1/sites/%d/wordpress", newest.ID))
	expectPage("https://"+newest.Domain+"/", "CI shop")
	fmt.Printf("ok: WordPress %s on PHP 8.4\n", st.Version)
	runJob(c, "POST", "/api/v1/phpmyadmin/install", nil)
	pmaSignIn(c, newest)
	fmt.Println("ok: phpMyAdmin set up again moves to PHP 8.4 and still signs in")
	removeWordPress(c, newest)
	fmt.Println("ok: WordPress removed: files and database gone, the site still runs PHP, a second removal is refused")

	oldest := findSite(c, phpDomain("8.1", base))
	for _, v := range []string{"8.4", "8.1"} {
		before := findSite(c, oldest.Domain).PHP
		runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d", oldest.ID), map[string]any{"php": v, "www": "off", "aliases": []string{}, "force_https": true})
		expectPage("https://"+oldest.Domain+"/v.php", "php="+v)
		pool := fmt.Sprintf("/etc/php/%s/fpm/pool.d/skp-%s.conf", before, oldest.Slug)
		expect(!fileExists(pool), "the PHP %s pool was left behind after moving to %s: %s", before, v, pool)
		fmt.Printf("ok: moved %s from PHP %s to %s\n", oldest.Domain, before, v)
	}

	for _, v := range phpVersions {
		if err := siteDelete(c, phpDomain(v, base)); err != nil {
			return err
		}
	}
	return nil
}

func installEveryPHP(c *client) {
	var st stackStatus
	code, err := c.do("GET", "/api/v1/stack", nil, &st)
	expect(err == nil && code == 200, "stack status: %d %v", code, err)
	var missing []string
	for _, p := range st.Stack.PHP {
		if !p.Installed {
			missing = append(missing, p.Version)
		}
	}
	if len(missing) > 0 {
		runJob(c, "POST", "/api/v1/stack/install", map[string]any{"php": missing})
	}
	code, err = c.do("GET", "/api/v1/stack", nil, &st)
	expect(err == nil && code == 200, "stack status: %d %v", code, err)
	var installed []string
	for _, p := range st.Stack.PHP {
		if p.Installed {
			installed = append(installed, p.Version)
		}
	}
	expect(strings.Join(installed, ",") == strings.Join(phpVersions, ","), "PHP versions installed: %v, want %v", installed, phpVersions)
	fmt.Printf("ok: installed PHP %s (the panel offered %d versions)\n", strings.Join(missing, ", "), len(st.Stack.PHP))
}

func writeSiteFile(c *client, siteID int64, path, content string) {
	var saved map[string]any
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d/files/content", siteID), map[string]any{"path": path, "content": content, "create": true}, &saved)
	expect(err == nil && code == 200, "write %s: %d %v %v", path, code, err, saved)
}

var visitor = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}, //nolint:gosec // local test CA
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func expectPage(url, want string) {
	resp, err := visitor.Get(url)
	expect(err == nil, "GET %s: %v", url, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	expect(resp.StatusCode == 200 && strings.Contains(string(body), want), "GET %s: %d, want %q in %.300s", url, resp.StatusCode, want, body)
	expect(resp.Header.Get("Server") == "nginx", "GET %s: Server %q shows the Nginx version", url, resp.Header.Get("Server"))
}

// HTTPS for a name no site serves gets no page at all, never another site's.
func expectUnknownNameRefused(host string) {
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: host}, //nolint:gosec // only checks that nothing answers
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, "127.0.0.1:443")
		},
	}}
	resp, err := client.Get("https://" + host + "/")
	if err == nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		expect(false, "HTTPS for %s, which no site serves, answered %d: %.200s", host, resp.StatusCode, body)
	}
	fmt.Printf("ok: HTTPS for %s, which no site serves, gets no page (%v)\n", host, err)
}

func expectRedirect(url, to string) {
	resp, err := visitor.Get(url)
	expect(err == nil, "GET %s: %v", url, err)
	resp.Body.Close()
	expect(resp.StatusCode == http.StatusMovedPermanently && resp.Header.Get("Location") == to, "GET %s: %d to %q, want 301 to %q", url, resp.StatusCode, resp.Header.Get("Location"), to)
}
