package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Save must never follow a symlink planted at the temp path: the file it
// writes holds GitHub tokens, so following one hands them to whoever planted
// it.
func TestSaveDoesNotWriteThroughAPrePlantedTempSymlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	victim := filepath.Join(dir, "victim")

	if err := os.WriteFile(victim, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, path+".tmp"); err != nil {
		t.Fatal(err)
	}

	c := &Config{}
	c.GitHub.Tokens = []string{"ghp_supersecret"}
	_ = Save(path, c)

	data, err := os.ReadFile(victim)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original" {
		t.Fatalf("Save wrote through the planted symlink; victim now holds %q", data)
	}
}

// A config holding credentials is only as protected as the directory around
// it: a group/world-writable directory lets another user swap the file.
func TestLoadRejectsCredentialConfigInAWritableDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"github":{"tokens":["ghp_x"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })

	if _, err := Load(path); err == nil {
		t.Fatal("expected Load to refuse a credential config in a world-writable directory")
	}
}

// The ordinary case must keep working.
func TestLoadAcceptsSecureCredentialConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"github":{"tokens":["ghp_x"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("a 0600 config in a 0700 directory must load, got: %v", err)
	}
	if len(c.GitHub.Tokens) != 1 {
		t.Fatalf("tokens = %v", c.GitHub.Tokens)
	}
}

// Save must round-trip through Load.
func TestSaveThenLoadRoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	c := &Config{}
	c.GitHub.Tokens = []string{"ghp_roundtrip"}
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GitHub.Tokens) != 1 || got.GitHub.Tokens[0] != "ghp_roundtrip" {
		t.Fatalf("tokens = %v", got.GitHub.Tokens)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("saved config mode = %v, want 0600", info.Mode().Perm())
	}
}
