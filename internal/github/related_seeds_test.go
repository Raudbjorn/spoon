package github

import (
	"context"
	"os"
	"slices"
	"testing"
)

func TestRelatedSeedsPreferRootsAndRemainReachable(t *testing.T) {
	up := relatedFixtureRepo(t)
	root := relatedFixtureGit(t, up, "rev-parse", "HEAD")
	for i := 0; i < 8; i++ {
		relatedFixtureCommit(t, up, "main.go", "package fixture\n"+string(rune('a'+i)), "work")
	}
	req, opts := relatedFixtureRequest(up, up)
	req.UpstreamDefault = "main"
	opts.initialDepth = 2
	got := inspectRelatedSeedsWith(t.Context(), req, opts)
	if got.Incomplete || got.Reason != "" || len(got.SHAs) != relatedSeedCount || got.SHAs[0] != root {
		t.Fatalf("seeds = %+v, root=%s", got, root)
	}
	for _, sha := range got.SHAs {
		relatedFixtureGit(t, up, "merge-base", "--is-ancestor", sha, "main")
	}
	if again := inspectRelatedSeedsWith(t.Context(), req, opts); !slices.Equal(got.SHAs, again.SHAs) {
		t.Fatalf("unstable seeds: %v vs %v", got.SHAs, again.SHAs)
	}
}

func TestRelatedSeedsIncludeIndependentBranchRoots(t *testing.T) {
	up := relatedFixtureRepo(t)
	mainRoot := relatedFixtureGit(t, up, "rev-parse", "HEAD")
	relatedFixtureGit(t, up, "checkout", "--orphan", "independent")
	relatedFixtureGit(t, up, "rm", "-rf", ".")
	otherRoot := relatedFixtureCommit(t, up, "other.go", "package other\n", "independent history")
	req, opts := relatedFixtureRequest(up, up)
	got := inspectRelatedSeedsWith(t.Context(), req, opts)
	if got.Incomplete || !slices.Contains(got.SHAs, mainRoot) || !slices.Contains(got.SHAs, otherRoot) {
		t.Fatalf("independent root missing: %+v", got)
	}
}

func TestRelatedSeedsReportPartialHistoryAndBranchLimits(t *testing.T) {
	up := relatedFixtureRepo(t)
	root := relatedFixtureGit(t, up, "rev-parse", "HEAD")
	head := relatedFixtureCommit(t, up, "change.go", "package changed\n", "change")
	relatedFixtureGit(t, up, "branch", "side")
	req, opts := relatedFixtureRequest(up, up)
	opts.initialDepth, opts.maxDepth = 1, 1
	got := inspectRelatedSeedsWith(t.Context(), req, opts)
	if !got.Incomplete || got.Reason != "history_limit" || !slices.Contains(got.SHAs, head) || slices.Contains(got.SHAs, root) {
		t.Fatalf("shallow boundary misrepresented: %+v", got)
	}
	opts.initialDepth, opts.maxDepth, opts.maxBranches = 50, 50, 1
	got = inspectRelatedSeedsWith(t.Context(), req, opts)
	if !got.Incomplete || got.Reason != "branch_limit" || !slices.Contains(got.SHAs, root) {
		t.Fatalf("branch truncation lost: %+v", got)
	}
}

func TestRelatedSeedsCleanupOnCancellationAndDiskLimit(t *testing.T) {
	up := relatedFixtureRepo(t)
	for _, diskLimit := range []bool{false, true} {
		req, opts := relatedFixtureRequest(up, up)
		opts.tempRoot = t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		if diskLimit {
			opts.maxScratchBytes = 1
		} else {
			cancel()
		}
		got := inspectRelatedSeedsWith(ctx, req, opts)
		cancel()
		if !got.Incomplete || got.Reason == "" || len(got.SHAs) != 0 {
			t.Fatalf("failed scan claimed usable evidence: %+v", got)
		}
		files, err := os.ReadDir(opts.tempRoot)
		if err != nil || len(files) != 0 {
			t.Fatalf("scratch cleanup: %v %v", files, err)
		}
	}
}
