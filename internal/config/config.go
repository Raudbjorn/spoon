// Package config defines spoon's on-disk user configuration: the persisted,
// validated settings that `spoon setup` writes and re-checks. It is JSON
// (the house format across spoon's caches) at
// $XDG_CONFIG_HOME/spoon/config.json (falling back to ~/.config/spoon/).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// CurrentVersion is the schema version written into new/updated config files.
const CurrentVersion = 1

// Config is the root user configuration. Zero values mean "unset"; omitempty
// keeps the written file minimal.
type Config struct {
	Version  int            `json:"version"`
	Forge    ForgeConfig    `json:"forge,omitempty"`
	GitHub   GitHubConfig   `json:"github,omitempty"`
	Embedder EmbedderConfig `json:"embedder,omitempty"`
	Reranker ModelConfig    `json:"reranker,omitempty"`
	Labeler  ModelConfig    `json:"labeler,omitempty"`
}

// ModelConfig points one OpenVINO-backed feature (reranker, labeler) at a
// model directory and device.
type ModelConfig struct {
	// ModelPath is the OVMS-style model directory.
	ModelPath string `json:"modelPath,omitempty"`
	// Device is the OpenVINO device ("GPU" default).
	Device string `json:"device,omitempty"`
}

// EmbedderConfig configures the in-process fastembed embedder that powers
// persistence and semantic search. fastembed is the only backend; an empty
// Backend means fastembed. It runs inside the spoon process — no external
// services. (The legacy ModelPath/Device/Pooling fields are retained only so
// old config files still parse; they are ignored.)
type EmbedderConfig struct {
	// Backend is "fastembed" (the default) or empty, which means fastembed.
	Backend string `json:"backend,omitempty"`
	// Deprecated: openvino embedder fields, ignored. Kept for back-compat parse.
	ModelPath string `json:"modelPath,omitempty"`
	Device    string `json:"device,omitempty"`
	Pooling   string `json:"pooling,omitempty"`
	// FastEmbed settings. The persistent semantic model remains fixed; these
	// fields record its cache and batching configuration.
	Model     string `json:"model,omitempty"`
	CacheDir  string `json:"cacheDir,omitempty"`
	MaxLength int    `json:"maxLength,omitempty"`
	BatchSize int    `json:"batchSize,omitempty"`
}

// GitHubConfig configures authenticated identities, process pacing, and
// optional ProxyScrape-backed transport routing.
type GitHubConfig struct {
	Tokens            []string    `json:"tokens,omitempty"`
	RequestsPerMinute float64     `json:"requestsPerMinute,omitempty"`
	Proxy             ProxyConfig `json:"proxy,omitempty"`
}

type ProxyConfig struct {
	Enabled           bool   `json:"enabled,omitempty"`
	APIKeyFile        string `json:"apiKeyFile,omitempty"`
	StaticFile        string `json:"staticFile,omitempty"`
	WhitelistPublicIP *bool  `json:"whitelistPublicIp,omitempty"`
	CacheTTL          string `json:"cacheTtl,omitempty"`
}

// ForgeConfig records the default forge provider.
type ForgeConfig struct {
	Provider string `json:"provider,omitempty"` // "github" | "gitlab"
	Host     string `json:"host,omitempty"`     // self-hosted GitLab/GHES hostname
}

// DefaultPath returns $XDG_CONFIG_HOME/spoon/config.json, falling back to
// ~/.config/spoon/config.json.
func DefaultPath() (string, error) {
	cfgHome := os.Getenv("XDG_CONFIG_HOME")
	if cfgHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		cfgHome = filepath.Join(home, ".config")
	}
	return filepath.Join(cfgHome, "spoon", "config.json"), nil
}

// Load reads and validates the config at path. If the file does not exist it
// returns a wrapped os.ErrNotExist (test with errors.Is); callers treat that as
// "no config yet".
func Load(path string) (*Config, error) {
	// One open, one inode: stat the handle we actually read from. Checking the
	// mode of a path and then reading that path again leaves a window in which
	// the two need not describe the same file.
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat config %s: %w", path, err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	if bytesContainCredentials(data) {
		if info.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("config %s contains credentials and is readable by group/other; run chmod 600 %s", path, path)
		}
		// A 0600 file in a directory others can write is still swappable, so
		// the mode of the file alone does not establish that these bytes are
		// the ones the owner put there.
		if err := checkDirNotWritableByOthers(filepath.Dir(path)); err != nil {
			return nil, fmt.Errorf("config %s contains credentials but %w", path, err)
		}
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	c.normalizeLegacy()
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	if err := validateCredentialFile(c.GitHub.Proxy.APIKeyFile, "github.proxy.apiKeyFile"); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	if err := validateCredentialFile(c.GitHub.Proxy.StaticFile, "github.proxy.staticFile"); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return &c, nil
}

// Save writes c to path as indented JSON, creating parent directories. The
// write is atomic (temp file + rename) so a crash can't truncate the config.
func Save(path string, c *Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	// Apply the same credential-file checks Load performs, so setup can never
	// write a config that the next command refuses to load.
	if err := validateCredentialFile(c.GitHub.Proxy.APIKeyFile, "github.proxy.apiKeyFile"); err != nil {
		return err
	}
	if err := validateCredentialFile(c.GitHub.Proxy.StaticFile, "github.proxy.staticFile"); err != nil {
		return err
	}
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	// MkdirAll leaves an existing directory's mode alone, and older versions
	// created this one 0755, so tighten it explicitly.
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("secure config dir %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// CreateTemp picks an unpredictable name and creates with O_EXCL, so a
	// symlink cannot be planted at the destination in advance to redirect this
	// write — which matters because these bytes can hold GitHub tokens.
	f, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config in %s: %w", dir, err)
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once the rename below has succeeded
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return fmt.Errorf("secure %s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	// os.Rename cannot overwrite an existing destination on Windows. Elsewhere
	// the rename is atomic, and removing the destination first would open a
	// window in which a crash leaves no config at all.
	if runtime.GOOS == "windows" {
		_ = os.Remove(path)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmp, path, err)
	}
	return nil
}

// checkDirNotWritableByOthers reports an error when dir is group- or
// world-writable, which would let another user replace files inside it.
func checkDirNotWritableByOthers(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("its directory %s cannot be checked: %w", dir, err)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("its directory %s is writable by group/other; run chmod 700 %s", dir, dir)
	}
	return nil
}

func bytesContainCredentials(data []byte) bool {
	var raw struct {
		GitHub struct {
			Tokens []string `json:"tokens"`
			Proxy  struct {
				APIKeyFile string `json:"apiKeyFile"`
			} `json:"proxy"`
		} `json:"github"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	return len(raw.GitHub.Tokens) > 0 || raw.GitHub.Proxy.APIKeyFile != ""
}

func validateCredentialFile(path, field string) error {
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s %q: %w", field, path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s %q must reference a regular file", field, path)
	}
	if info.Mode().Perm()&0o400 == 0 {
		return fmt.Errorf("%s %q must be owner-readable", field, path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s %q contains credentials and is readable by group/other; run chmod 600 %s", field, path, path)
	}
	return nil
}

// LoadDefault loads the config from DefaultPath as an optional defaults layer.
// Returns (nil, nil) when no config exists; (nil, err) when one exists but is
// unreadable/invalid (callers should warn but continue — a run must not fail on
// a bad config); (cfg, nil) on success. Honors $SPOON_NO_CONFIG=1 (returns
// nil, nil) so the layer can be disabled.
func LoadDefault() (*Config, error) {
	if os.Getenv("SPOON_NO_CONFIG") == "1" {
		return nil, nil
	}
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	c, err := Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return c, err
}

// Coalesce returns the first non-empty string, or "" if all are empty. Used to
// layer precedence: Coalesce(flag, env, config).
func Coalesce(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// normalizeLegacy rewrites embedder backends written by older spoon versions
// to the empty backend (which resolves to fastembed), so a stale config file
// degrades cleanly instead of failing every load. Covers since-removed
// external backends (ollama, sidecar, openai) and the retired in-process
// backends (builtin, lexical, openvino). Non-backend embedder fields (fastembed
// model/cache) are preserved.
func (c *Config) normalizeLegacy() {
	switch strings.ToLower(c.Embedder.Backend) {
	case "ollama", "sidecar", "openai", "builtin", "lexical", "openvino":
		c.Embedder.Backend = ""
	}
}

var (
	validProviders = map[string]bool{"": true, "github": true, "gitlab": true}
	validBackends  = map[string]bool{"": true, "fastembed": true}
)

// Validate checks enum fields. Empty values are allowed (mean "unset").
func (c *Config) Validate() error {
	if !validProviders[strings.ToLower(c.Forge.Provider)] {
		return fmt.Errorf("forge.provider %q must be 'github' or 'gitlab'", c.Forge.Provider)
	}
	if !validBackends[strings.ToLower(c.Embedder.Backend)] {
		return fmt.Errorf("embedder.backend %q must be 'fastembed' (or empty)", c.Embedder.Backend)
	}
	if math.IsNaN(c.GitHub.RequestsPerMinute) || math.IsInf(c.GitHub.RequestsPerMinute, 0) || c.GitHub.RequestsPerMinute < 0 || c.GitHub.RequestsPerMinute > 900 {
		return fmt.Errorf("github.requestsPerMinute must be a finite value in (0, 900] when set")
	}
	if c.GitHub.Proxy.CacheTTL != "" {
		if _, err := time.ParseDuration(c.GitHub.Proxy.CacheTTL); err != nil {
			return fmt.Errorf("github.proxy.cacheTtl: %w", err)
		}
	}
	return nil
}
