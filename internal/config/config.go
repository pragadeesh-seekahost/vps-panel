// Package config loads the panel configuration from /etc/skpanel/config.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"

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
