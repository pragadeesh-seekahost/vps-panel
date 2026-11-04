// Package config loads the panel configuration from /etc/skpanel/config.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const DefaultPath = "/etc/skpanel/config.toml"

type Config struct {
	// Listen is the HTTPS address the panel API/UI binds to.
	Listen string `toml:"listen"`
	// DataDir holds state.db, metrics.db and job data.
	DataDir string `toml:"data_dir"`
	// LogDir holds panel, audit and auth logs.
	LogDir string `toml:"log_dir"`
	// TLSDir holds the panel certificate and key; it must be writable by PanelUser.
	TLSDir string `toml:"tls_dir"`
	// AgentSocket is the Unix socket the root agent listens on.
	AgentSocket string `toml:"agent_socket"`
	// PanelUser is the unprivileged system user the API runs as. Only this
	// user and root may talk to the agent.
	PanelUser string `toml:"panel_user"`
	// LogLevel is one of debug, info, warn, error.
	LogLevel string `toml:"log_level"`
	// ClaimWithRootPassword lets an unclaimed server be claimed with root's
	// password as well as the claim code.
	ClaimWithRootPassword bool `toml:"claim_with_root_password"`

	Update Update `toml:"update"`
	ACME   ACME   `toml:"acme"`
}

// ACME configures where site certificates come from.
type ACME struct {
	// DirectoryURL is the ACME server; Let's Encrypt production by default.
	DirectoryURL string `toml:"directory_url"`
	// CAFile adds trusted roots for talking to the ACME server (test CAs).
	CAFile string `toml:"ca_file"`
	// SkipPreflight skips the DNS and HTTP reachability check (tests only).
	SkipPreflight bool `toml:"skip_preflight"`
}

// Update configures where signed releases come from and where they go.
// The owner's preferences (auto-update, channel, window) live separately in
// PolicyFile so the panel can change them.
type Update struct {
	MetadataURL string `toml:"metadata_url"`
	TargetsURL  string `toml:"targets_url"`
	// RootFile is the trusted TUF root shipped with the panel.
	RootFile   string `toml:"root_file"`
	PolicyFile string `toml:"policy_file"`
	StateDir   string `toml:"state_dir"`
	Prefix     string `toml:"prefix"`
}

func Default() Config {
	return Config{
		Listen:      ":8443",
		DataDir:     "/var/lib/skpanel",
		LogDir:      "/var/log/skpanel",
		TLSDir:      "/etc/skpanel/tls",
		AgentSocket: "/run/skpanel/agent.sock",
		PanelUser:   "skpanel",
		LogLevel:    "info",

		ClaimWithRootPassword: true,

		Update: Update{
			MetadataURL: "https://updates.seekahost.com/skpanel/metadata",
			TargetsURL:  "https://updates.seekahost.com/skpanel/targets",
			RootFile:    "/etc/skpanel/update/root.json",
			PolicyFile:  "/etc/skpanel/update.json",
			StateDir:    "/var/lib/skpanel/update",
			Prefix:      "/opt/skpanel",
		},
		ACME: ACME{DirectoryURL: "https://acme-v02.api.letsencrypt.org/directory"},
	}
}

// Load reads the config file at path on top of the defaults. A missing file
// is not an error: the defaults are returned.
func Load(path string) (Config, error) {
	cfg := Default()
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, cfg.Validate()
		}
		return cfg, fmt.Errorf("config %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return cfg, fmt.Errorf("config %s: unknown keys %v", path, undecoded)
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return fmt.Errorf("listen %q: %w", c.Listen, err)
	}
	for name, p := range map[string]string{
		"data_dir": c.DataDir, "log_dir": c.LogDir, "tls_dir": c.TLSDir, "agent_socket": c.AgentSocket,
	} {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%s must be an absolute path, got %q", name, p)
		}
	}
	for name, p := range map[string]string{
		"update.root_file": c.Update.RootFile, "update.policy_file": c.Update.PolicyFile,
		"update.state_dir": c.Update.StateDir, "update.prefix": c.Update.Prefix,
	} {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%s must be an absolute path, got %q", name, p)
		}
	}
	for name, u := range map[string]string{"update.metadata_url": c.Update.MetadataURL, "update.targets_url": c.Update.TargetsURL} {
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://127.0.0.1") && !strings.HasPrefix(u, "http://localhost") {
			return fmt.Errorf("%s must be https (got %q)", name, u)
		}
	}
	if !strings.HasPrefix(c.ACME.DirectoryURL, "https://") {
		return fmt.Errorf("acme.directory_url must be https (got %q)", c.ACME.DirectoryURL)
	}
	if c.ACME.CAFile != "" && !filepath.IsAbs(c.ACME.CAFile) {
		return fmt.Errorf("acme.ca_file must be an absolute path, got %q", c.ACME.CAFile)
	}
	if c.PanelUser == "" {
		return errors.New("panel_user must be set")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log_level %q: want debug, info, warn or error", c.LogLevel)
	}
	return nil
}

// EnsureDirs creates the directories the API process writes to.
func (c Config) EnsureDirs() error {
	for _, d := range []string{c.DataDir, c.LogDir, c.TLSDir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	return nil
}
