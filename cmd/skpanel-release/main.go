// Command skpanel-release builds and signs the static update repository that
// panels download from. It is a release-pipeline tool: it never ships on
// customer servers.
//
//	skpanel-release init      --repo DIR --keys DIR
//	skpanel-release publish   --repo DIR --keys DIR --channel stable --version 1.2.3 \
//	                          --artifact amd64=dist/skpanel_1.2.3_linux_amd64.tar.gz \
//	                          [--artifact arm64=...] [--revoke 1.2.2] [--min-version 1.2.0]
//	skpanel-release timestamp --repo DIR --keys DIR     (run daily)
//	skpanel-release root      --repo DIR                 (print the trusted root.json)
//
// Production: keep keys/root.key offline (hardware token or an air-gapped
// machine). targets.key and snapshot.key belong to the release pipeline;
// timestamp.key to the daily re-signing job. Upload the repo directory's
// metadata/ and targets/ to the update server as static files.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "skpanel-release: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: skpanel-release <init|publish|timestamp|root> [flags]")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	repo := fs.String("repo", "", "repository directory")
	keys := fs.String("keys", "", "signing keys directory")
	channel := fs.String("channel", "stable", "release channel")
	ver := fs.String("version", "", "release version (semver)")
	minVersion := fs.String("min-version", "", "force servers below this version to update")
	notes := fs.String("notes-url", "", "release notes URL")
	downgrade := fs.Bool("allow-downgrade", false, "publish a version not newer than the channel's latest")
	var artifacts, revoke multi
	fs.Var(&artifacts, "artifact", "ARCH=PATH of a release tarball (repeatable)")
	fs.Var(&revoke, "revoke", "version to withdraw (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *repo == "" {
		return errors.New("--repo is required")
	}
	now := time.Now()
	switch args[0] {
	case "init":
		if *keys == "" {
			return errors.New("--keys is required")
		}
		if err := release.Init(*repo, *keys, now); err != nil {
			return err
		}
		fmt.Printf("Repository created in %s; keys in %s.\nInstall %s/metadata/1.root.json on servers as /etc/skpanel/update/root.json.\n", *repo, *keys, *repo)
	case "publish":
		if *keys == "" || *ver == "" || len(artifacts) == 0 {
			return errors.New("--keys, --version and at least one --artifact are required")
		}
		m := map[string]string{}
		for _, a := range artifacts {
			arch, path, ok := strings.Cut(a, "=")
			if !ok {
				return fmt.Errorf("--artifact %q: want ARCH=PATH", a)
			}
			m[arch] = path
		}
		err := release.Publish(*repo, *keys, release.PublishOptions{
			Channel: *channel, Version: *ver, Artifacts: m, Revoke: revoke,
			MinVersion: *minVersion, NotesURL: *notes, AllowDowngrade: *downgrade,
		}, now)
		if err != nil {
			return err
		}
		fmt.Printf("Published %s to %s.\n", *ver, *channel)
	case "timestamp":
		if *keys == "" {
			return errors.New("--keys is required")
		}
		if err := release.RefreshTimestamp(*repo, *keys, now); err != nil {
			return err
		}
		fmt.Println("Timestamp re-signed.")
	case "root":
		b, err := release.RootJSON(*repo)
		if err != nil {
			return err
		}
		os.Stdout.Write(b)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	return nil
}
