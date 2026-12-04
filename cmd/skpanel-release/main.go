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

type options struct {
	repo, keys, channel, version, minVersion, notes string
	downgrade                                       bool
	artifacts, revoke                               multi
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: skpanel-release <init|publish|timestamp|root> [flags]")
	}
	var o options
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.StringVar(&o.repo, "repo", "", "repository directory")
	fs.StringVar(&o.keys, "keys", "", "signing keys directory")
	fs.StringVar(&o.channel, "channel", "stable", "release channel")
	fs.StringVar(&o.version, "version", "", "release version (semver)")
	fs.StringVar(&o.minVersion, "min-version", "", "force servers below this version to update")
	fs.StringVar(&o.notes, "notes-url", "", "release notes URL")
	fs.BoolVar(&o.downgrade, "allow-downgrade", false, "publish a version not newer than the channel's latest")
	fs.Var(&o.artifacts, "artifact", "ARCH=PATH of a release tarball (repeatable)")
	fs.Var(&o.revoke, "revoke", "version to withdraw (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if o.repo == "" {
		return errors.New("--repo is required")
	}
	if o.keys == "" && args[0] != "root" {
		return errors.New("--keys is required")
	}
	now := time.Now()
	switch args[0] {
	case "init":
		if err := release.Init(o.repo, o.keys, now); err != nil {
			return err
		}
		fmt.Printf("Repository created in %s; keys in %s.\nInstall %s/metadata/1.root.json on servers as /etc/skpanel/update/root.json.\n", o.repo, o.keys, o.repo)
	case "publish":
		return publish(o, now)
	case "timestamp":
		if err := release.RefreshTimestamp(o.repo, o.keys, now); err != nil {
			return err
		}
		fmt.Println("Timestamp re-signed.")
	case "root":
		b, err := release.RootJSON(o.repo)
		if err != nil {
			return err
		}
		os.Stdout.Write(b)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	return nil
}

func publish(o options, now time.Time) error {
	if o.version == "" || len(o.artifacts) == 0 {
		return errors.New("--keys, --version and at least one --artifact are required")
	}
	m := map[string]string{}
	for _, a := range o.artifacts {
		arch, path, ok := strings.Cut(a, "=")
		if !ok {
			return fmt.Errorf("--artifact %q: want ARCH=PATH", a)
		}
		m[arch] = path
	}
	err := release.Publish(o.repo, o.keys, release.PublishOptions{
		Channel: o.channel, Version: o.version, Artifacts: m, Revoke: o.revoke,
		MinVersion: o.minVersion, NotesURL: o.notes, AllowDowngrade: o.downgrade,
	}, now)
	if err != nil {
		return err
	}
	fmt.Printf("Published %s to %s.\n", o.version, o.channel)
	return nil
}
