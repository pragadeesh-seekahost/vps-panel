// Command skpanel is the VPS control panel. One binary provides every
// component, selected by subcommand:
//
//	skpanel serve                       HTTPS API + web UI (runs as the unprivileged panel user)
//	skpanel agent                       privileged agent on a Unix socket (runs as root)
//	skpanel claim-token [--regenerate]  show the one-time code that claims this server
//	skpanel admin reset-password        set a new random password for the owner
//	skpanel admin disable-2fa           turn off two-step login so it can be set up again
//	skpanel update ...                  check for, install and roll back signed updates (root)
//	skpanel db backup --out FILE        consistent copy of the panel database
//	skpanel platform                    which supported system this is (the installer asks)
//	skpanel version                     print build information
package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

const usage = `usage: skpanel <command> [flags]

commands:
  serve                        run the HTTPS API and web UI
  agent                        run the privileged agent (root)
  claim-token [--regenerate]   show the code that claims this server
  admin reset-password         set a new random password for the owner
  admin disable-2fa            turn off two-step login so it can be set up again
  update check|apply|auto|rollback|status
                               signed panel updates (root)
  db backup --out FILE         consistent copy of the panel database
  db busy                      list the jobs the panel is running (the updater waits for them)
  db check FILE                fail if this version cannot take over the database (the installer asks)
  doctor [--json]              check that this server's panel is healthy
  platform                     show which supported system this is (exit 1 if none)
  support-bundle [--out FILE]  collect diagnostics for SeekaHost support, secrets removed (root)
  firstboot                    first-boot setup on a server built from the image (root)
  image-prep --yes             wipe machine-specific data before capturing an OS image (root)
  version                      print version information

common flags: --config PATH (default /etc/skpanel/config.toml)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "serve":
		err = runServe(args)
	case "agent":
		err = runAgent(args)
	case "claim-token":
		err = runClaimToken(args)
	case "admin":
		err = runAdmin(args)
	case "update":
		err = runUpdate(args)
	case "db":
		err = runDB(args)
	case "support-bundle":
		err = runSupportBundle(args)
	case "doctor":
		err = runDoctor(args)
	case "firstboot":
		err = runFirstboot(args)
	case "image-prep":
		err = runImagePrep(args)
	case "fs-worker": // internal: started by the agent as a site user
		err = runFSWorker(args)
	case "platform":
		err = runPlatform()
	case "version", "--version", "-v":
		fmt.Printf("skpanel %s (commit %s, built %s)\n", version.Version, version.Commit, version.Date)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "skpanel: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "skpanel: %v\n", err)
		os.Exit(1)
	}
}

// flags holds the flags every subcommand accepts.
type flags struct {
	*flag.FlagSet
	config string
	dev    bool
}

func newFlags(name string) *flags {
	f := &flags{FlagSet: flag.NewFlagSet(name, flag.ContinueOnError)}
	f.StringVar(&f.config, "config", config.DefaultPath, "path to config.toml")
	f.BoolVar(&f.dev, "dev", false, "development mode: allow running without root/panel user")
	return f
}

func (f *flags) load(args []string) (config.Config, error) {
	if err := f.Parse(args); err != nil {
		return config.Config{}, err
	}
	return config.Load(f.config)
}

func newLogger(level string) *slog.Logger {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(level))
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: lv}))
}

var errUsage = errors.New("see `skpanel help`")
