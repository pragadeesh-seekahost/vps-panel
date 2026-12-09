package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

type browserSession struct {
	Cookie string `json:"cookie"`
	CSRF   string `json:"csrf"`
}

// browserAccounts signs in one account per role and writes the sessions for test/browser/crawl.mjs.
func browserAccounts(c *client, domain, out string) error {
	s := findSite(c, domain)
	var list struct{ Sites []site }
	code, err := c.do("GET", "/api/v1/sites", nil, &list)
	expect(err == nil && code == 200, "sites: %d %v", code, err)
	sessions := map[string]browserSession{"owner": {c.st.Cookie, c.st.CSRF}}
	for _, role := range []string{"admin", "site_manager", "viewer"} {
		u, _, _ := roleAccount(c, "browser", role, s.ID)
		sessions[role] = browserSession{u.st.Cookie, u.st.CSRF}
	}
	b, _ := json.MarshalIndent(map[string]any{"base": c.st.Base, "site": s.ID, "sites": list.Sites, "sessions": sessions}, "", "  ")
	if err := os.WriteFile(out, b, 0o600); err != nil {
		return err
	}
	fmt.Println("ok: signed in as owner, admin, site manager and viewer for the browser test")
	return nil
}

// roleAccount adds prefix-role@ci.example.com and signs in with the password it chose itself.
func roleAccount(c *client, prefix, role string, siteID int64) (*client, int64, string) {
	email := prefix + "-" + role + "@ci.example.com"
	pw := prefix + "-" + role + "-passphrase-7"
	body := map[string]any{"email": email, "role": role}
	if role != "admin" {
		body["site_ids"] = []int64{siteID}
	}
	var created struct {
		User     struct{ ID int64 }
		Password string
	}
	code, err := c.do("POST", "/api/v1/users", body, &created)
	expect(err == nil && code == 201, "create %s: %d %v", role, code, err)
	u := &client{st: &state{Base: c.st.Base}, http: c.http}
	code, err = u.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": created.Password}, nil)
	expect(err == nil && code == 200, "%s login: %d %v", role, code, err)
	code, err = u.do("POST", "/api/v1/account/password", map[string]string{"current_password": created.Password, "new_password": pw}, nil)
	expect(err == nil && code == 204, "%s password: %d %v", role, code, err)
	if role == "admin" {
		var st auth.ClaimStart
		code, err = u.do("POST", "/api/v1/account/totp/setup", map[string]any{}, &st)
		expect(err == nil && code == 200, "admin two-step setup: %d %v", code, err)
		totp, _ := auth.TOTPCode(st.TOTPSecret, auth.TOTPStep(time.Now()))
		code, err = u.do("POST", "/api/v1/account/totp/confirm", map[string]string{"ticket": st.Ticket, "code": totp}, nil)
		expect(err == nil && code == 200, "admin two-step confirm: %d %v", code, err)
	}
	return u, created.User.ID, pw
}
