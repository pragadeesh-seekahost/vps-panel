// Command skpanel-release builds and signs the static update repository.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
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
	repo, keys, channel, version, minVersion, notes, url string
	downgrade                                            bool
	artifacts, revoke, rotate                            multi
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: skpanel-release <init|publish|refresh|renew-root|root> [flags]")
	}
	var o options
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.StringVar(&o.repo, "repo", "", "repository directory")
	fs.StringVar(&o.keys, "keys", "", "signing keys directory")
	fs.StringVar(&o.channel, "channel", "stable", "release channel")
	fs.StringVar(&o.version, "version", "", "release version (semver)")
	fs.StringVar(&o.minVersion, "min-version", "", "force servers below this version to update")
	fs.StringVar(&o.notes, "notes-url", "", "release notes URL")
	fs.StringVar(&o.url, "url", config.DefaultUpdateURL, "address the repository is served from, for the install script")
	fs.BoolVar(&o.downgrade, "allow-downgrade", false, "publish a version not newer than the channel's latest")
	fs.Var(&o.artifacts, "artifact", "ARCH=PATH of a release tarball (repeatable)")
	fs.Var(&o.revoke, "revoke", "version to withdraw (repeatable)")
	fs.Var(&o.rotate, "rotate", "renew-root: give this role (targets, snapshot or timestamp) a new key (repeatable)")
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
	case "refresh":
		if err := release.Refresh(o.repo, o.keys, now); err != nil {
			return err
		}
		fmt.Println("Signatures renewed.")
	case "renew-root":
		return renewRoot(o, now)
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
		MinVersion: o.minVersion, NotesURL: o.notes, AllowDowngrade: o.downgrade, InstallURL: o.url,
	}, now)
	if err != nil {
		return err
	}
	fmt.Printf("Published %s to %s.\n", o.version, o.channel)
	if o.channel == "stable" {
		fmt.Printf("Install command: curl -fsSL %s/%s | sudo bash\n", o.url, release.InstallerFile)
	}
	return nil
}

func renewRoot(o options, now time.Time) error {
	if err := release.RenewRoot(o.repo, o.keys, o.rotate, now); err != nil {
		return err
	}
	fmt.Printf("Root keys renewed until %s. Upload the new root.json with the metadata.\n", now.Add(release.DefaultRootExpiry).Format(time.DateOnly))
	if len(o.rotate) > 0 {
		fmt.Printf("New keys for %s are in %s: move them to the release pipeline, then run refresh there.\n", o.rotate.String(), o.keys)
	}
	return nil
}
