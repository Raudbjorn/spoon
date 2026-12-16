package github

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func relatedFixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if !relatedGitSupported {
		t.Skip("local Git process groups unavailable")
	}
	cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_DATE=2026-01-01T12:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T12:00:00Z", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func relatedFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	relatedFixtureGit(t, dir, "init", "-q", "--initial-branch=main", "--template=", ".")
	relatedFixtureCommit(t, dir, "main.go", "package fixture\n", "root "+filepath.Base(dir))
	return dir
}
func relatedFixtureCommit(t *testing.T, dir, path, text, message string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	relatedFixtureGit(t, dir, "add", "--", path)
	relatedFixtureGit(t, dir, "commit", "-q", "-m", message)
	return relatedFixtureGit(t, dir, "rev-parse", "HEAD")
}
func relatedFixtureClone(t *testing.T, upstream string) string {
	t.Helper()
	dir := t.TempDir()
	relatedFixtureGit(t, dir, "clone", "-q", "--no-local", "--template=", "file://"+upstream, ".")
	return dir
}
func relatedFixtureRequest(upstream, candidate string) (relatedGitRequest, relatedGitOptions) {
	return relatedGitRequest{Upstream: "owner/upstream", Candidate: "owner/candidate", Baseline: "owner/upstream", BaselineBranch: "main", CandidateDefault: "main", Compare: true}, relatedGitOptions{urls: map[string]string{"owner/upstream": "file://" + upstream, "owner/candidate": "file://" + candidate}}
}

func TestRelatedGitCompleteComparison(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	base := relatedFixtureGit(t, upstream, "rev-parse", "HEAD")
	candidate := relatedFixtureClone(t, upstream)
	upstreamHead := relatedFixtureCommit(t, upstream, "upstream.go", "package upstream\n", "upstream work")
	candidateHead := relatedFixtureCommit(t, candidate, "new.go", "package new\n", "add feature")
	req, opts := relatedFixtureRequest(upstream, candidate)
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.Evidence == nil || got.T2 == nil || !got.T2.Performed {
		t.Fatalf("result: %+v", got)
	}
	cmp := got.T2
	if cmp.AheadCount != 1 || cmp.BehindCount != 1 || cmp.BaseSHA != base || cmp.HeadSHA != candidateHead || cmp.UpstreamHeadSHA != upstreamHead {
		t.Fatalf("comparison: %+v", cmp)
	}
	if len(cmp.Diffs) != 1 || cmp.Diffs[0].Path != "new.go" || cmp.TotalAdditions != 1 || cmp.Diffs[0].PatchSource != "local_git" || len(cmp.Commits) != 1 {
		t.Fatalf("payload: %+v", cmp)
	}
}

func TestRelatedGitSideBranchMembershipKeepsBaseline(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	relatedFixtureGit(t, upstream, "branch", "historical")
	orphan := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-m", "new independent root")
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/main", orphan)
	req, opts := relatedFixtureRequest(upstream, candidate)
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.Evidence.UpstreamBranch != "historical" || got.T2 == nil || got.T2.Performed || got.Reason != "no_ancestor_with_selected_baseline" {
		t.Fatalf("result: %+v", got)
	}
}

func TestRelatedGitShallowPositiveIsNotExactDivergence(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	for i := 0; i < 4; i++ {
		relatedFixtureCommit(t, upstream, "next.go", strings.Repeat("x", i+1), "more history")
	}
	candidate := relatedFixtureClone(t, upstream)
	req, opts := relatedFixtureRequest(upstream, candidate)
	opts.initialDepth, opts.maxDepth = 1, 1
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.T2 == nil || got.T2.Performed || got.Reason != "incomplete_comparison_history" {
		t.Fatalf("shallow: %+v", got)
	}
	opts.maxDepth = 64
	got = inspectRelatedWith(context.Background(), req, opts)
	if got.T2 == nil || !got.T2.Performed || got.T2.AheadCount != 0 || got.T2.BehindCount != 0 {
		t.Fatalf("deepened: %+v", got)
	}
}

func TestRelatedGitDistantHistoryAndUnrelated(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	for i := 0; i < 4; i++ {
		relatedFixtureCommit(t, upstream, "up.go", strings.Repeat("u", i+1), "upstream")
		relatedFixtureCommit(t, candidate, "candidate.go", strings.Repeat("c", i+1), "candidate")
	}
	req, opts := relatedFixtureRequest(upstream, candidate)
	req.Compare = false
	opts.initialDepth, opts.maxDepth = 1, 1
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "unverified" || got.Evidence != nil {
		t.Fatalf("capped: %+v", got)
	}
	opts.maxDepth = 64
	got = inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.Evidence == nil {
		t.Fatalf("deepened: %+v", got)
	}
	other := relatedFixtureRepo(t)
	relatedFixtureCommit(t, other, "different.go", "different", "independent")
	req, opts = relatedFixtureRequest(upstream, other)
	got = inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "unrelated" || got.Evidence != nil {
		t.Fatalf("unrelated: %+v", got)
	}
}

func TestRelatedGitBranchCapCannotDisproveMembership(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	relatedFixtureGit(t, upstream, "branch", "historical")
	orphan := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-m", "unrelated root")
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/main", orphan)
	req, opts := relatedFixtureRequest(upstream, candidate)
	opts.maxBranches = 1
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "unverified" || got.Reason != "branch_limit" {
		t.Fatalf("result: %+v", got)
	}
}

func TestRelatedGitWitnessHeadsMustStayPinned(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	req, opts := relatedFixtureRequest(upstream, candidate)
	req.Compare = false
	initial := inspectRelatedWith(context.Background(), req, opts)
	if initial.Evidence == nil {
		t.Fatalf("initial: %+v", initial)
	}
	req.Expected = initial.Evidence
	req.Compare = true
	relatedFixtureCommit(t, candidate, "change.go", "change", "moved tip")
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "unverified" || got.Reason != "witness_heads_changed" || !got.Invalidated || got.T2 != nil || !got.ObservedAt.After(initial.ObservedAt) || !got.ObservedAt.After(initial.Evidence.VerifiedAt) {
		t.Fatalf("changed: %+v", got)
	}
}

func TestRelatedGitCancellationAndScratchCleanup(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	req, opts := relatedFixtureRequest(upstream, candidate)
	opts.tempRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := inspectRelatedWith(ctx, req, opts)
	if got.Status != "unverified" || got.Evidence != nil {
		t.Fatalf("cancelled: %+v", got)
	}
	entries, err := os.ReadDir(opts.tempRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("scratch not cleaned: %v %v", entries, err)
	}
	opts.maxScratchBytes = 1
	got = inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "unverified" || got.Reason != "scratch_space_limit" {
		t.Fatalf("disk bound: %+v", got)
	}
	entries, err = os.ReadDir(opts.tempRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("scratch not cleaned: %v %v", entries, err)
	}
}

func TestRelatedGitIgnoresInheritedGitEnvironment(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	req, opts := relatedFixtureRequest(upstream, candidate)
	t.Setenv("GIT_DIR", upstream)
	t.Setenv("GIT_WORK_TREE", upstream)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_0", "/nonexistent")
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.T2 == nil || !got.T2.Performed {
		t.Fatalf("result: %+v", got)
	}
}

func TestRelatedGitLimitsAndMetadata(t *testing.T) {
	if !relatedGitSupported {
		t.Skip("local Git process groups unavailable")
	}
	b := relatedLimitedBuffer{limit: 3}
	if _, err := b.Write([]byte("four")); err == nil || b.Len() != 0 {
		t.Fatalf("unbounded output: %v", err)
	}
	if _, err := parseRelatedCommits([]byte("bad\x00metadata")); err == nil {
		t.Fatal("accepted malformed metadata")
	}
	for _, name := range []string{"owner/repo/extra", "../repo", "owner/--option", "https://github.com/owner/repo"} {
		if validRelatedFullName(name) {
			t.Fatalf("accepted %q", name)
		}
	}
	// A missing executable must remain unknown rather than becoming an empty comparison.
	t.Setenv("PATH", t.TempDir())
	req := relatedGitRequest{Upstream: "a/b", Candidate: "c/d", Baseline: "a/b", Budget: time.Second}
	got := inspectRelated(context.Background(), req)
	if got.Status != "unverified" || got.T2 != nil {
		t.Fatalf("missing git: %+v", got)
	}
}

func TestRelatedGitMultipleMergeBasesAreUnavailable(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	root := relatedFixtureGit(t, upstream, "rev-parse", "HEAD")
	a := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", root, "-m", "left")
	b := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", root, "-m", "right")
	u := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", a, "-p", b, "-m", "merge upstream")
	c := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", b, "-p", a, "-m", "merge candidate")
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/main", u)
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/candidate", c)
	candidate := relatedFixtureClone(t, upstream)
	relatedFixtureGit(t, candidate, "update-ref", "refs/heads/main", c)
	req, opts := relatedFixtureRequest(upstream, candidate)
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.T2 == nil || got.T2.Performed || got.Reason != "multiple_merge_bases" {
		t.Fatalf("criss-cross: %+v", got)
	}
}

func TestRelatedGitHiddenMergeParentCannotSupplyExactCounts(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	root := relatedFixtureGit(t, upstream, "rev-parse", "HEAD")
	common := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", root, "-m", "common")
	other := root
	for i := 0; i < 4; i++ {
		other = relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", other, "-m", "long side history")
	}
	merged := relatedFixtureGit(t, upstream, "commit-tree", "HEAD^{tree}", "-p", common, "-p", other, "-m", "merge with hidden parent history")
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/main", common)
	relatedFixtureGit(t, upstream, "update-ref", "refs/heads/candidate", merged)
	candidate := relatedFixtureClone(t, upstream)
	relatedFixtureGit(t, candidate, "update-ref", "refs/heads/main", merged)
	req, opts := relatedFixtureRequest(upstream, candidate)
	opts.initialDepth, opts.maxDepth = 2, 2
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.Status != "verified" || got.T2 == nil || got.T2.Performed {
		t.Fatalf("hidden parent: %+v", got)
	}
	opts.maxDepth = 64
	got = inspectRelatedWith(context.Background(), req, opts)
	if got.T2 == nil || !got.T2.Performed || got.T2.AheadCount != 5 || got.T2.BehindCount != 0 {
		t.Fatalf("complete parent paths: %+v", got)
	}
}

func TestRelatedGitSelectsDivergentSideBranch(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	relatedFixtureGit(t, candidate, "switch", "-c", "feature")
	head := relatedFixtureCommit(t, candidate, "feature.go", "package feature\n", "feature work")
	req, opts := relatedFixtureRequest(upstream, candidate)
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.T2 == nil || !got.T2.Performed || !got.T2.IsBranchWork || got.T2.ActiveBranch != "feature" || got.T2.HeadSHA != head {
		t.Fatalf("side branch: %+v", got)
	}
}

func TestRelatedGitOutputLimitCancelsBlockedWriter(t *testing.T) {
	if !relatedGitSupported {
		t.Skip("local Git process groups unavailable")
	}
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			dir := t.TempDir()
			redirect := ""
			if stream == "stderr" {
				redirect = " >&2"
			}
			script := "#!/bin/sh\nwhile :; do printf '%01024d' 0" + redirect + "; done\n"
			if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			started := time.Now()
			_, err := (relatedGitRunner{dir: dir}).run(ctx, 128<<10, "spam")
			if err == nil || err.Error() != "output_limit" {
				t.Fatalf("output limit: %v", err)
			}
			if elapsed := time.Since(started); elapsed >= 2*time.Second {
				t.Fatalf("writer waited for deadline: %v", elapsed)
			}
		})
	}
}

func TestRelatedGitStopsHelperDescendants(t *testing.T) {
	if !relatedGitSupported {
		t.Skip("local Git process groups unavailable")
	}
	for _, mode := range []string{"cancelled", "leader_exited"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "descendant-write")
			script := "#!/bin/sh\n/bin/sh -c '/bin/sleep 1; printf leaked > \"$1\"' child \"$PWD/descendant-write\" >/dev/null 2>&1 &\n"
			if mode == "cancelled" {
				script += "wait\n"
			}
			if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			_, err := (relatedGitRunner{dir: dir}).run(ctx, 1024, "fixture")
			if mode == "cancelled" && err == nil {
				t.Fatal("expected cancellation")
			}
			if mode == "leader_exited" && err != nil {
				t.Fatalf("leader exit: %v", err)
			}
			time.Sleep(1200 * time.Millisecond)
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("Git descendant wrote after command completion: %v", err)
			}
		})
	}
}

func TestRelatedGitUnsupportedPlatform(t *testing.T) {
	if relatedGitSupported {
		t.Skip("platform supports process groups")
	}
	got := inspectRelated(context.Background(), relatedGitRequest{})
	if got.Status != "unsupported" || got.Reason != "local_git_platform_unsupported" {
		t.Fatalf("unsupported platform: %+v", got)
	}
}

func TestRelatedGitPartialCloneComparison(t *testing.T) {
	up := relatedFixtureRepo(t)
	cand := relatedFixtureClone(t, up)
	relatedFixtureCommit(t, up, "up.go", "package up\n", "up work")
	head := relatedFixtureCommit(t, cand, "new.go", "package new\n", "new feature")
	for _, repo := range []string{up, cand} {
		relatedFixtureGit(t, repo, "config", "uploadpack.allowFilter", "true")
		relatedFixtureGit(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	}
	req, opts := relatedFixtureRequest(up, cand)
	got := inspectRelatedWith(context.Background(), req, opts)
	if got.T2 == nil || !got.T2.Performed || got.T2.HeadSHA != head || len(got.T2.Diffs) != 1 || got.T2.Diffs[0].Patch == "" {
		t.Fatalf("partial fetch lost exact comparison: %+v", got)
	}
}

func TestRelatedShutdownWaitsForScratchRemoval(t *testing.T) {
	if !relatedGitSupported {
		t.Skip("local Git process groups unavailable")
	}
	bin, scratch := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n: > running\nexec /bin/sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	p := NewGHProvider(nil, AuthStatus{})
	if err := p.ConfigureRelatedRepos([]string{"other/copy"}); err != nil {
		t.Fatal(err)
	}
	p.relatedInspect = func(ctx context.Context, req relatedGitRequest) relatedGitResult {
		return inspectRelatedWith(ctx, req, relatedGitOptions{tempRoot: scratch})
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go p.inspectRelatedRepo(ctx, relatedGitRequest{Upstream: "up/root", Baseline: "up/root", Candidate: "other/copy"})
	for {
		if files, err := filepath.Glob(filepath.Join(scratch, "*", "running")); err == nil && len(files) == 1 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("Git helper did not start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	p.CloseRelatedGit()
	if files, err := os.ReadDir(scratch); err != nil || len(files) != 0 || ctx.Err() != nil {
		t.Fatalf("shutdown failed to cancel Git and remove its scratch directory, files=%v err=%v context=%v", files, err, ctx.Err())
	}
}

func TestRelatedAdmissionDoesNotRequireThirdBaseline(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	req, opts := relatedFixtureRequest(upstream, relatedFixtureClone(t, upstream))
	req.Baseline = "third/missing"
	req.Compare = false
	admitted := inspectRelatedWith(t.Context(), req, opts)
	if admitted.Status != "verified" || admitted.Evidence == nil || admitted.T2 != nil {
		t.Fatalf("unavailable baseline prevented admission: %+v", admitted)
	}
	req.Expected, req.Compare = admitted.Evidence, true
	if result := inspectRelatedWith(t.Context(), req, opts); result.Invalidated || result.T2 != nil || result.Reason != "missing fixture repository" {
		t.Fatalf("missing baseline should only block comparison: %+v", result)
	}
}
