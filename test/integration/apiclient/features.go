package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func fetchSite(host, path string) (int, string) {
	cl := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}} //nolint:gosec // local test CA
	resp, err := cl.Get("https://" + host + path)
	expect(err == nil, "GET https://%s%s: %v", host, path, err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func phpSettings(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	var cur struct {
		Site struct {
			PHP         string         `json:"php"`
			WWW         string         `json:"www"`
			Aliases     []string       `json:"aliases"`
			ForceHTTPS  bool           `json:"force_https"`
			PHPSettings map[string]any `json:"php_settings"`
		} `json:"site"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d", s.ID), nil, &cur)
	expect(err == nil && code == 200 && cur.Site.PHPSettings["memory_mb"] == float64(256), "site: %d %v %+v", code, err, cur)
	update := func(settings map[string]any) int {
		var res struct {
			Job job `json:"job"`
		}
		code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{
			"php": cur.Site.PHP, "www": cur.Site.WWW, "aliases": cur.Site.Aliases, "force_https": cur.Site.ForceHTTPS, "php_settings": settings,
		}, &res)
		if code == 202 {
			waitJob(c, res.Job.ID, 5*time.Minute)
		}
		expect(err == nil, "update: %v", err)
		return code
	}
	expect(update(map[string]any{"memory_mb": 32, "upload_mb": 128, "max_execution": 300, "max_input_vars": 3000, "display_errors": false}) == 422, "a 32 MB memory limit was accepted")
	expect(update(map[string]any{"memory_mb": 512, "upload_mb": 700, "max_execution": 600, "max_input_vars": 9000, "display_errors": false}) == 202, "update refused")

	pub := filepath.Join("/home", "s_"+s.Slug, "public")
	writeAs(s.Slug, filepath.Join(pub, "ci-ini.php"), `<?php echo ini_get("memory_limit"),"|",ini_get("upload_max_filesize"),"|",ini_get("post_max_size"),"|",ini_get("max_execution_time"),"|",ini_get("max_input_vars");`)
	code, body := fetchSite(domain, "/ci-ini.php")
	expect(code == 200 && body == "512M|700M|700M|600|9000", "PHP sees %d %q", code, body)
	conf := readFile(filepath.Join("/etc/nginx/skpanel/sites", s.Slug+".conf"))
	expect(strings.Contains(conf, "client_max_body_size 701m;") && strings.Contains(conf, "fastcgi_read_timeout 630s;"), "Nginx limits not updated")

	expect(update(map[string]any{"memory_mb": 256, "upload_mb": 128, "max_execution": 300, "max_input_vars": 3000, "display_errors": false}) == 202, "reset refused")
	code, body = fetchSite(domain, "/ci-ini.php")
	expect(code == 200 && strings.HasPrefix(body, "256M|128M"), "after reset PHP sees %q", body)
	fmt.Println("ok: PHP settings reach PHP and Nginx; bad values refused; defaults restored")
	return nil
}

func customCert(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: domain},
		DNSNames: []string{domain, "www." + domain}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(60 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	expect(err == nil, "make certificate: %v", err)
	kd, _ := x509.MarshalECPrivateKey(key)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}))

	var bad map[string]any
	code, _ := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/ssl/upload", s.ID), map[string]any{"certificate": certPEM, "private_key": keyPEM, "chain": "", "allow_untrusted": false}, &bad)
	expect(code == 422, "an untrusted certificate was accepted without the box ticked: %d", code)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	od, _ := x509.MarshalECPrivateKey(other)
	code, _ = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/ssl/upload", s.ID), map[string]any{"certificate": certPEM, "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: od})), "chain": "", "allow_untrusted": true}, &bad)
	expect(code == 422, "a key that does not match was accepted: %d", code)

	var res struct {
		Job    job      `json:"job"`
		Covers []string `json:"covers"`
	}
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/ssl/upload", s.ID), map[string]any{"certificate": certPEM, "private_key": keyPEM, "chain": "", "allow_untrusted": true}, &res)
	expect(err == nil && code == 202 && len(res.Covers) == 2, "upload: %d %v %+v %v", code, err, res, bad)
	waitJob(c, res.Job.ID, 5*time.Minute)
	served := func() *x509.Certificate {
		conn, err := tls.Dial("tcp", "127.0.0.1:443", &tls.Config{ServerName: domain, InsecureSkipVerify: true}) //nolint:gosec // reading the served certificate
		expect(err == nil, "TLS to %s: %v", domain, err)
		defer conn.Close()
		return conn.ConnectionState().PeerCertificates[0]
	}
	expect(served().SerialNumber.Cmp(tmpl.SerialNumber) == 0, "Nginx does not serve the uploaded certificate")
	var site struct {
		Site struct {
			SSLSource string `json:"ssl_source"`
		} `json:"site"`
	}
	c.do("GET", fmt.Sprintf("/api/v1/sites/%d", s.ID), nil, &site)
	expect(site.Site.SSLSource == "custom", "ssl_source = %q", site.Site.SSLSource)

	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/ssl", s.ID), nil, &res)
	expect(err == nil && code == 202, "switch back: %d %v", code, err)
	waitJob(c, res.Job.ID, 10*time.Minute)
	expect(strings.Contains(served().Issuer.CommonName, "Pebble"), "Let's Encrypt (Pebble) certificate not back: %s", served().Issuer.CommonName)
	c.do("GET", fmt.Sprintf("/api/v1/sites/%d", s.ID), nil, &site)
	expect(site.Site.SSLSource == "letsencrypt", "ssl_source after switching back = %q", site.Site.SSLSource)
	fmt.Println("ok: own certificate checked, installed and served; switched back to Let's Encrypt")
	return nil
}

func phpMyAdmin(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	if st := getStack(c); pmaPHP(phpOffered(st.Stack.Codename)) == "" {
		phpMyAdminBlocked(c, st.Stack.Codename)
		return nil
	}
	setupPhpMyAdmin(c)
	pmaSignIn(c, s)
	fmt.Println("ok: phpMyAdmin set up from the pinned release; one-click sign-in shows the site's tables; sign-out ends it")
	return nil
}

func pmaSignIn(c *client, s site) {
	db := wordPressDatabase(c, s)
	var opened struct {
		URL string `json:"url"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/phpmyadmin", s.ID), map[string]string{"db": db}, &opened)
	expect(err == nil && code == 200 && strings.HasPrefix(opened.URL, "/pma/"), "open: %d %v %+v", code, err, opened)

	get := pmaBrowser(c)
	code, _, body := get(opened.URL)
	signedIn := strings.Contains(body, db) && regexp.MustCompile(`[a-z0-9]+_options\b`).MatchString(body) && !strings.Contains(body, "input_password")
	if i := strings.Index(body, "<body"); i > 0 {
		body = body[i:]
	}
	expect(code == 200 && signedIn, "phpMyAdmin page: %d %.1500s", code, body)
	code, _, body = get("/pma/index.php?route=/server/databases")
	expect(code == 200 && !strings.Contains(body, "information_schema</a>") && strings.Contains(body, db), "server databases: %d", code)
	for _, p := range []string{"/pma/config.inc.php", "/pma/setup/index.php", "/pma/libraries/vendor_config.php", "/pma/show_config_errors.php"} {
		code, _, _ = get(p)
		expect(code == 404, "%s answered %d", p, code)
	}
	code, _, _ = get("/pma/js/messages.php?l=en")
	expect(code == 200, "messages: %d", code)

	code, _, body = get("/pma/skpanel-logout")
	expect(code == 200 && strings.Contains(body, "Signed out"), "logout: %d", code)
	code, path, _ := get(opened.URL)
	expect(code == 200 && path == "/pma/skpanel-ended", "after logout: %d %s", code, path)
}

// Where no PHP phpMyAdmin runs on can be installed, the panel says why and setting it up is refused
// with that reason, before anything is downloaded.
func phpMyAdminBlocked(c *client, codename string) {
	var st struct {
		Installed bool   `json:"installed"`
		Blocked   string `json:"blocked"`
	}
	code, err := c.do("GET", "/api/v1/phpmyadmin", nil, &st)
	expect(err == nil && code == 200 && !st.Installed && strings.Contains(st.Blocked, "none of them can be installed"), "status on %s: %d %v %+v", codename, code, err, st)
	var r struct {
		Job job `json:"job"`
	}
	code, err = c.do("POST", "/api/v1/phpmyadmin/install", nil, &r)
	expect(err == nil && code == 202, "set up: %d %v", code, err)
	j := waitJobEnd(c, r.Job.ID, 5*time.Minute)
	expect(j.State == "failed" && strings.Contains(j.Error, st.Blocked), "set up on %s: %s %q", codename, j.State, j.Error)
	expect(!fileExists("/usr/local/lib/skpanel/phpmyadmin"), "phpMyAdmin was downloaded although it cannot run")
	fmt.Printf("ok: phpMyAdmin is not offered on %s, and says why: %s\n", codename, st.Blocked)
}

func setupPhpMyAdmin(c *client) {
	var st struct {
		Installed bool `json:"installed"`
		Ready     bool `json:"ready"`
	}
	code, err := c.do("GET", "/api/v1/phpmyadmin", nil, &st)
	expect(err == nil && code == 200 && !st.Installed, "status before setup: %d %v %+v", code, err, st)
	runJob(c, "POST", "/api/v1/phpmyadmin/install", nil)
	code, err = c.do("GET", "/api/v1/phpmyadmin", nil, &st)
	expect(err == nil && code == 200 && st.Ready, "status after setup: %+v", st)
}

func wordPressDatabase(c *client, s site) string {
	var dbs struct {
		DBs []struct {
			Name string `json:"name"`
		} `json:"dbs"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID), nil, &dbs)
	expect(err == nil && code == 200, "databases: %d %v", code, err)
	db := ""
	for _, d := range dbs.DBs {
		if d.Name != s.Slug+"_app" {
			db = d.Name
		}
	}
	expect(db != "", "no WordPress database in %+v", dbs)
	return db
}

func pmaBrowser(c *client) func(path string) (int, string, string) {
	jar, _ := cookiejar.New(nil)
	base, _ := url.Parse(c.st.Base)
	jar.SetCookies(base, []*http.Cookie{{Name: "__Host-skp_session", Value: c.st.Cookie, Path: "/", Secure: true}})
	browser := &http.Client{Jar: jar, Timeout: 60 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}} //nolint:gosec // the panel's own certificate
	return func(path string) (int, string, string) {
		resp, err := browser.Get(c.st.Base + path)
		expect(err == nil, "GET %s: %v", path, err)
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Request.URL.Path, string(b)
	}
}
