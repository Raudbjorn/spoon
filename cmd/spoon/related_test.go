package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
	gh "github.com/svnbjrn/spoon/internal/github"
)

type discoveryConfigForge struct {
	forge.Forge
	enabled bool
}

func TestSpoonDiscoveryOffByDefaultRetainsManualCandidates(t *testing.T) {
	provider := gh.NewGHProvider(nil, gh.AuthStatus{})
	if err := provider.ConfigureRelatedRepos([]string{"known/copy"}); err != nil {
		t.Fatal(err)
	}
	if err := configureRelatedDiscovery(provider, forge.AuthInfo{Provider: forge.ProviderGitHub}, "up/repo", "", false); err != nil {
		t.Fatal(err)
	}
	if provider.RelatedDiscoveryEnabled() || !provider.ExplicitRelatedReposEnabled() || !provider.RelatedReposEnabled() {
		t.Fatal("explicit candidates must not opt in to automatic search")
	}
}

func (f *discoveryConfigForge) ConfigureRelatedDiscovery(enabled bool) error {
	f.enabled = enabled
	return nil
}

func TestSpoonRelatedDiscoveryScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		provider  forge.Provider
		host      string
		repo      string
		requested bool
		want      bool
	}{
		// Searching commit history and running local Git require explicit opt-in.
		{"default", forge.ProviderGitHub, "github.com", "up/repo", false, false},
		{"picker", forge.ProviderGitHub, "github.com", "", true, true},
		{"opt in", forge.ProviderGitHub, "github.com", "up/repo", true, true},
		{"topic", forge.ProviderGitHub, "github.com", "topic:go", true, false},
		{"enterprise", forge.ProviderGitHub, "github.example.com", "up/repo", true, false},
		{"enterprise URL", forge.ProviderGitHub, "", "https://github.example.com/up/repo", true, false},
		{"gitlab", forge.ProviderGitLab, "gitlab.com", "up/repo", true, false},
		{"gitea", forge.ProviderGitea, "codeberg.org", "up/repo", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &discoveryConfigForge{}
			if err := configureRelatedDiscovery(fake, forge.AuthInfo{Provider: tc.provider, Host: tc.host}, tc.repo, tc.host, tc.requested); err != nil {
				t.Fatal(err)
			}
			if fake.enabled != tc.want {
				t.Fatalf("enabled=%v, want %v", fake.enabled, tc.want)
			}
		})
	}
}

func TestSpoonRelatedFlagsRejectBeforeAcquisition(t *testing.T) {
	if os.Getenv("SPOON_RELATED_FLAG_HELPER") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"spoon"}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("missing helper argument separator")
	}
	for _, args := range [][]string{
		{"up/repo", "--related-repo"},
		{"up/repo", "--related-repo", "../bad"},
		{"up/repo", "--related-discovery", "--related-repo", "../bad"},
		{"topic:go", "--related-repo", "other/copy"},
		{"gitlab.com/up/repo", "--related-repo", "other/copy"},
		{"up/repo", "second/repo", "--related-repo", "other/copy"},
		{"--related-repo", "other/copy"},
	} {
		root := t.TempDir()
		commandArgs := append([]string{"-test.run=^TestSpoonRelatedFlagsRejectBeforeAcquisition$", "--"}, args...)
		cmd := exec.Command(os.Args[0], commandArgs...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "XDG_CACHE_HOME=" + filepath.Join(root, "cache"), "SPOON_NO_CONFIG=1", "SPOON_RELATED_FLAG_HELPER=1"}
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "Error:") || strings.Contains(string(out), "Unknown flag") {
			t.Fatalf("args=%v err=%v output=%s", args, err, out)
		}
	}
}
