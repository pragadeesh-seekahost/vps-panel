package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// The admin commands are for the server's owner at the root shell (SSH or
// VNC console) when they cannot get into the panel. They act on the panel
// database directly.

// dropToPanelUser switches a root process to the panel user before it
// touches the database, so files it creates stay owned by that user.
func dropToPanelUser(cfg config.Config, dev bool) error {
	if os.Geteuid() != 0 {
		if dev {
			return nil
		}
		return errors.New("run this command as root (sudo)")
	}
	u, err := user.Lookup(cfg.PanelUser)
	if err != nil {
		return fmt.Errorf("panel user %q: %w", cfg.PanelUser, err)
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	// Go applies these to every thread (Linux, Go 1.16+).
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

func openForAdmin(f *flags, args []string) (*panel, error) {
	cfg, err := f.load(args)
	if err != nil {
		return nil, err
	}
	if err := dropToPanelUser(cfg, f.dev); err != nil {
		return nil, err
	}
	return openPanel(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func runClaimToken(args []string) error {
	f := newFlags("claim-token")
	regen := f.Bool("regenerate", false, "issue a new code and invalidate the old one")
	p, err := openForAdmin(f, args)
	if err != nil {
		return err
	}
	defer p.db.Close()
	ctx := context.Background()
	if claimed, err := p.auth.IsClaimed(ctx); err != nil {
		return err
	} else if claimed {
		owner, _ := p.auth.OwnerEmail(ctx)
		fmt.Printf("This server is already claimed by %s.\n", owner)
		fmt.Println("Forgot the password? Run: sudo skpanel admin reset-password")
		return nil
	}
	var token string
	if *regen {
		token, err = p.auth.RegenerateClaimToken(ctx)
	} else {
		if err = p.auth.EnsureClaimToken(ctx); err == nil {
			token, err = p.auth.ClaimToken()
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("Claim code: %s\n", token)
	fmt.Println("Open the panel in your browser and enter this code to create your admin account.")
	return nil
}

func runAdmin(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	sub, rest := args[0], args[1:]
	f := newFlags("admin " + sub)
	email := f.String("email", "", "account email (default: the owner)")
	p, err := openForAdmin(f, rest)
	if err != nil {
		return err
	}
	defer p.db.Close()
	ctx := context.Background()
	if *email == "" {
		if *email, err = p.auth.OwnerEmail(ctx); err != nil {
			return err
		}
		if *email == "" {
			return errors.New("this server has not been claimed yet; run: sudo skpanel claim-token")
		}
	}
	switch sub {
	case "reset-password":
		pw, err := p.auth.ResetPassword(ctx, *email)
		if errors.Is(err, auth.ErrNotFound) {
			return fmt.Errorf("no account with email %s", *email)
		}
		if err != nil {
			return err
		}
		fmt.Printf("New password for %s: %s\n", *email, pw)
		fmt.Println("All sessions were signed out. Sign in and change this password under Settings > Security.")
	case "disable-2fa":
		if err := p.auth.DisableTOTP(ctx, *email); errors.Is(err, auth.ErrNotFound) {
			return fmt.Errorf("no account with email %s", *email)
		} else if err != nil {
			return err
		}
		fmt.Printf("Two-step login is off for %s and all sessions were signed out.\n", *email)
		fmt.Println("You will be asked to set up a new authenticator app the next time you sign in.")
	default:
		return fmt.Errorf("unknown admin command %q; %w", sub, errUsage)
	}
	return nil
}

// runDB implements `skpanel db backup --out FILE`: a consistent copy of the
// live database (VACUUM INTO), taken as the panel user.
func runDB(args []string) error {
	if len(args) > 0 && args[0] == "busy" {
		return runDBBusy(args[1:])
	}
	if len(args) == 2 && args[0] == "check" {
		return store.CheckUpgradable(context.Background(), args[1])
	}
	if len(args) == 0 || args[0] != "backup" {
		return errors.New("usage: skpanel db backup --out FILE | skpanel db busy | skpanel db check FILE")
	}
	f := newFlags("db backup")
	out := f.String("out", "", "destination file (must not exist)")
	p, err := openForAdmin(f, args[1:])
	if err != nil {
		return err
	}
	defer p.db.Close()
	if *out == "" {
		return errors.New("--out is required")
	}
	if _, err := p.db.ExecContext(context.Background(), "VACUUM INTO ?", *out); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// busyWindow bounds how old a running job may be and still hold an update
// back: a row left "running" by a panel that crashed and never came back
// must not block the update that may fix it.
const busyWindow = 12 * time.Hour

// runDBBusy prints the title of every job the panel is running, one per
// line (nothing when idle). The updater asks before restarting the panel.
func runDBBusy(args []string) error {
	f := newFlags("db busy")
	p, err := openForAdmin(f, args)
	if err != nil {
		return err
	}
	defer p.db.Close()
	running, err := jobs.Running(context.Background(), p.db, time.Now().Add(-busyWindow))
	if err != nil {
		return err
	}
	for _, j := range running {
		fmt.Println(j.Title)
	}
	return nil
}
