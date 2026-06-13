package pattern

import (
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestReadmeDeltaKeepsOnlyForkLines(t *testing.T) {
	upstream := "# fd\n\nA fast alternative to find.\n\n## Install\n"
	fork := "# fd\n\nA fast alternative to find.\n\nThis fork adds Everything-search integration on Windows.\n\n## Install\n"
	got := ReadmeDelta(upstream, fork, 0)
	if got != "This fork adds Everything-search integration on Windows." {
		t.Errorf("delta = %q", got)
	}
}

func TestReadmeDeltaIgnoresBadgesAndWhitespaceVariants(t *testing.T) {
	upstream := "Title line here\n"
	fork := "Title   line  here\n[![CI](badge.svg)](link)\n![logo](x.png)\nNew prose line worth keeping\n"
	got := ReadmeDelta(upstream, fork, 0)
	if got != "New prose line worth keeping" {
		t.Errorf("delta = %q (whitespace variants and badges must be excluded)", got)
	}
}

func TestReadmeDeltaEmptyForkReadme(t *testing.T) {
	if got := ReadmeDelta("anything", "  \n ", 0); got != "" {
		t.Errorf("delta = %q, want empty", got)
	}
}

func TestBuildDigestOrderAndCommitFilePairing(t *testing.T) {
	commits := []forge.AheadCommit{
		{Message: "Merge branch main"}, // dropped
		{Message: "extract backend interface", Files: []forge.FileDiff{
			{Path: "src/backend/mod.rs"}, {Path: "src/scan.rs"},
		}},
		{Message: "extract backend interface"}, // duplicate subject, dropped
		{Message: "add everything backend"},    // no files fetched for this one
	}
	got := BuildDigest(commits, "src/backend/mod.rs\nsrc/scan.rs", "This fork adds a pluggable search backend.", 0)

	lines := strings.Split(got, "\n")
	if lines[0] != "This fork adds a pluggable search backend." {
		t.Errorf("readme delta must lead the digest, got first line %q", lines[0])
	}
	if lines[1] != "extract backend interface :: src/backend/mod.rs src/scan.rs" {
		t.Errorf("commit must be paired with its files, got %q", lines[1])
	}
	if lines[2] != "add everything backend" {
		t.Errorf("file-less commit must appear bare, got %q", lines[2])
	}
	if !strings.Contains(got, "src/scan.rs") {
		t.Errorf("paths block missing from digest:\n%s", got)
	}
}

func TestBuildDigestCaps(t *testing.T) {
	commits := []forge.AheadCommit{{Message: strings.Repeat("x", 50)}}
	got := BuildDigest(commits, strings.Repeat("p/", 600), "", 80)
	if len(got) > 80 {
		t.Errorf("digest length %d exceeds cap 80", len(got))
	}
}
