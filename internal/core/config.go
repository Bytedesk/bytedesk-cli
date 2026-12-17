// Package core holds the on-disk configuration model and loader.
//
// Config files only ever hold non-sensitive fields (server URL, profile
// names, current profile). Credentials live in the OS keychain or are
// supplied explicitly via stdin/env; they are never written here.
//
// License: AGPL-3.0
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// ConfigDirEnv overrides the config directory. Tests set it to a temp dir.
const ConfigDirEnv = "BYTEDESK_CLI_CONFIG_DIR"

// ServerEnv lets CI inject a server URL without a config file.
const ServerEnv = "BYTEDESK_SERVER"

// Profile is one server × account pair.
type Profile struct {
	Name   string `json:"name"`
	Server string `json:"server"`
	// Username is informational only; the secret is in the keychain.
	Username string `json:"username,omitempty"`
}

// Config is the whole on-disk document.
type Config struct {
	// CurrentProfile is the name of the active profile, or "" when unset.
	CurrentProfile string             `json:"currentProfile,omitempty"`
	Profiles       map[string]Profile `json:"profiles"`
	// AllowInsecureLoopback opts into http://127.0.0.1 / localhost for local dev.
	AllowInsecureLoopback bool `json:"allowInsecureLoopback,omitempty"`
}

// New returns an empty config.
func New() *Config {
	return &Config{Profiles: map[string]Profile{}}
}

// Dir returns the config directory: $BYTEDESK_CLI_CONFIG_DIR, else the OS
// standard per-user config dir under "bytedesk-cli".
func Dir() (string, error) {
	if d := os.Getenv(ConfigDirEnv); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errsInternal(err)
	}
	return filepath.Join(base, "bytedesk-cli"), nil
}

// Path returns the config file path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.json"), nil
}

// Load reads the config, returning an empty one when absent.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	c := New()
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", p, err)
	}
	if c.Profiles == nil {
		c.Profiles = map[string]Profile{}
	}
	return c, nil
}

// Save writes the config atomically with 0600 permissions.
func (c *Config) Save() error {
	d, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(d, "config.json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return os.Rename(tmp, p)
}

// Current returns the active profile, or an error naming the problem.
func (c *Config) Current() (*Profile, error) {
	if c.CurrentProfile == "" {
		return nil, errors.New("no current profile; run `bytedesk profile add` then `bytedesk profile use <name>`")
	}
	p, ok := c.Profiles[c.CurrentProfile]
	if !ok {
		return nil, fmt.Errorf("current profile %q not found; run `bytedesk profile use <name>`", c.CurrentProfile)
	}
	cp := p
	return &cp, nil
}

// SortedProfileNames returns profile names in lexical order.
func (c *Config) SortedProfileNames() []string {
	names := make([]string, 0, len(c.Profiles))
	for n := range c.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func errsInternal(err error) error { return fmt.Errorf("config dir: %w", err) }
