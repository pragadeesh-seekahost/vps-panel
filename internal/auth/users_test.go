package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestUserManagement(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, done := f.claim(t)
	owner := done.Session
	now := f.clock.Unix()
	for _, d := range []string{"a.example.com", "b.example.com"} {
		if _, err := f.db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES (?, ?, ?, 'static', 'active', ?)`,
			d, d[:1], "s_"+d[:1], now); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := f.svc.CreateUser(ctx, owner, "dev@example.com", RoleSiteManager, nil, meta); !errors.Is(err, ErrNeedSites) {
		t.Fatalf("no sites: %v", err)
	}
	if _, _, err := f.svc.CreateUser(ctx, owner, "dev@example.com", RoleSiteManager, []int64{99}, meta); !errors.Is(err, ErrUnknownSite) {
		t.Fatalf("unknown site: %v", err)
	}
	if _, _, err := f.svc.CreateUser(ctx, owner, "nope", RoleViewer, []int64{1}, meta); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("bad email: %v", err)
	}
	if _, _, err := f.svc.CreateUser(ctx, owner, "x@example.com", RoleOwner, nil, meta); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("second owner: %v", err)
	}
	dev, temp, err := f.svc.CreateUser(ctx, owner, "dev@example.com", RoleSiteManager, []int64{1}, meta)
	if err != nil || temp == "" || !dev.MustChangePassword {
		t.Fatalf("create: %+v %q %v", dev, temp, err)
	}
	if _, _, err := f.svc.CreateUser(ctx, owner, "DEV@example.com", RoleViewer, []int64{1}, meta); !errors.Is(err, ErrUserExists) {
		t.Fatalf("duplicate: %v", err)
	}

	res, err := f.svc.Login(ctx, "dev@example.com", temp, meta)
	if err != nil || res.SessionToken == "" || !res.Session.User.MustChangePassword {
		t.Fatalf("first login: %+v %v", res, err)
	}
	sess, err := f.svc.Authenticate(ctx, res.SessionToken)
	if err != nil || !sess.User.MustChangePassword {
		t.Fatalf("authenticate: %+v %v", sess, err)
	}
	if err := f.svc.ChangePassword(ctx, sess, temp, "a-much-better-passphrase-7", meta); err != nil {
		t.Fatal(err)
	}
	if sess, _ = f.svc.Authenticate(ctx, res.SessionToken); sess.User.MustChangePassword {
		t.Fatal("still must change password")
	}
	if ids, _ := f.svc.SiteScopes(ctx, dev.ID); len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("scopes %v", ids)
	}

	admin, adminPass, err := f.svc.CreateUser(ctx, owner, "admin@example.com", RoleAdmin, nil, meta)
	if err != nil {
		t.Fatal(err)
	}
	ares, _ := f.svc.Login(ctx, "admin@example.com", adminPass, meta)
	adminSess := ares.Session
	if _, _, err := f.svc.CreateUser(ctx, adminSess, "admin2@example.com", RoleAdmin, nil, meta); !errors.Is(err, ErrCannotManage) {
		t.Fatalf("admin created admin: %v", err)
	}
	if err := f.svc.UpdateUser(ctx, adminSess, owner.User.ID, RoleViewer, []int64{1}, meta); !errors.Is(err, ErrCannotManage) {
		t.Fatalf("admin demoted the owner: %v", err)
	}
	if err := f.svc.DeleteUser(ctx, adminSess, admin.ID, meta); !errors.Is(err, ErrCannotManage) {
		t.Fatalf("admin deleted itself: %v", err)
	}
	if err := f.svc.UpdateUser(ctx, adminSess, dev.ID, RoleViewer, []int64{1, 2}, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, res.SessionToken); err == nil {
		t.Fatal("session survived a role change")
	}
	if ids, _ := f.svc.SiteScopes(ctx, dev.ID); len(ids) != 2 {
		t.Fatalf("scopes after update %v", ids)
	}
	pw, err := f.svc.ResetUserPassword(ctx, adminSess, dev.ID, meta)
	if err != nil || pw == "" {
		t.Fatal(err)
	}
	if _, err := f.svc.Login(ctx, "dev@example.com", "a-much-better-passphrase-7", meta); err == nil {
		t.Fatal("old password works after reset")
	}
	users, err := f.svc.ListUsers(ctx)
	if err != nil || len(users) != 3 || users[0].Role != RoleOwner || users[2].Email != "dev@example.com" || len(users[2].SiteIDs) != 2 {
		t.Fatalf("list %+v %v", users, err)
	}
	if err := f.svc.DeleteUser(ctx, owner, admin.ID, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, ares.SessionToken); err == nil {
		t.Fatal("deleted account still signed in")
	}
}

// Another request can delete a user between reading it and changing it.
func TestChangingADeletedUser(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	err := f.db.Tx(ctx, func(tx *sql.Tx) error { return updateUser(ctx, tx, 42, `role = ?`, RoleViewer) })
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("changing a deleted user: %v", err)
	}
}

// A two-step reset from the panel is logged once, under the person who did it.
func TestResetTwoStepIsLoggedUnderThePerson(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, done := f.claim(t)
	admin, _, err := f.svc.CreateUser(ctx, done.Session, "admin@example.com", RoleAdmin, nil, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ResetUserTOTP(ctx, done.Session, admin.ID, meta); err != nil {
		t.Fatal(err)
	}
	rows, err := f.db.QueryContext(ctx, `SELECT actor, ip, action FROM audit_log WHERE target = ?`, "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var actor, ip, action string
		if err := rows.Scan(&actor, &ip, &action); err != nil {
			t.Fatal(err)
		}
		if action != "user.create" {
			got = append(got, actor+" "+ip+" "+action)
		}
	}
	want := done.Session.User.Email + " " + meta.IP + " user.totp_reset"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("log entries for the reset: %q, want [%q]", got, want)
	}
}
