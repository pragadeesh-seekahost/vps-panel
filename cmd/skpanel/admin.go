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

func runDB(args []string) error {
	if len(args) > 0 && args[0] == "busy" {
		return runDBBusy(args[1:])
	}
	if len(args) == 2 && args[0] == "check" {
		return store.CheckUpgradable(context.Background(), args[1])
	}
	if len(args) > 0 && args[0] == "make-room" {
		return runDBMakeRoom(args[1:])
	}
	if len(args) == 0 || args[0] != "backup" {
		return errors.New("usage: skpanel db backup --out FILE | skpanel db busy | skpanel db check FILE | skpanel db make-room")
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

// A job left "running" by a crashed panel must not block the update that may fix it.
const busyWindow = 12 * time.Hour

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

// runDBMakeRoom releases the room kept in reserve when the disk is full (see store.ReserveSize).
// systemd runs it as root before building the panel's sandbox, which itself needs a little room.
func runDBMakeRoom(args []string) error {
	f := newFlags("db make-room")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	if f.NArg() > 0 {
		return errors.New("usage: skpanel db make-room [--config FILE]")
	}
	released, err := store.MakeRoom(cfg.DataDir)
	if released {
		fmt.Printf("The disk is full: released the %d MB kept in reserve so the panel can start.\n", store.ReserveSize>>20)
	}
	return err
}
