package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

const (
	relatedGitBudget              = 5 * time.Minute
	relatedMaxBranches            = 200
	relatedMaxCommits             = 100_000
	relatedMaxGraphBytes          = 16 << 20
	relatedMaxMetadataBytes       = 4 << 20
	relatedMaxScratchBytes  int64 = 1 << 30
)

type relatedGitRequest struct {
	Upstream, Candidate, Baseline, BaselineBranch, UpstreamDefault, CandidateDefault string
	Compare                                                                          bool
	Expected                                                                         *forge.RelationshipEvidence
	Budget                                                                           time.Duration
}

type relatedGitResult struct {
	Evidence       *forge.RelationshipEvidence
	T2             *forge.T2Data
	Status, Reason string
	Invalidated    bool
	ObservedAt     time.Time
	Elapsed        time.Duration
}

// relatedGitOptions is only a fixture seam; production never accepts a clone URL.
type relatedGitOptions struct {
	urls                                            map[string]string
	tempRoot                                        string
	initialDepth, maxDepth, maxBranches, maxCommits int
	maxScratchBytes                                 int64
}

func inspectRelated(ctx context.Context, req relatedGitRequest) relatedGitResult {
	return inspectRelatedWith(ctx, req, relatedGitOptions{})
}

func inspectRelatedWith(ctx context.Context, req relatedGitRequest, opts relatedGitOptions) (result relatedGitResult) {
	started := time.Now()
	result.ObservedAt = started.UTC()
	result.Status = "unverified"
	defer func() {
		result.Elapsed = time.Since(started)
		if result.Evidence != nil {
			result.Status = "verified"
			if req.Compare && result.T2 == nil {
				result.T2 = &forge.T2Data{CompareSource: "local_git", UnavailableReason: result.Reason}
			}
		}
	}()
	if !relatedGitSupported {
		result.Status = "unsupported"
		result.Reason = "local_git_platform_unsupported"
		return
	}
	if !validRelatedFullName(req.Upstream) || !validRelatedFullName(req.Candidate) || (req.Compare && !validRelatedFullName(req.Baseline)) {
		result.Reason = "invalid repository identity"
		return
	}
	if req.Budget <= 0 {
		req.Budget = relatedGitBudget
	}
	if req.Budget > relatedGitBudget {
		req.Budget = relatedGitBudget
	}
	ctx, cancel := context.WithTimeout(ctx, req.Budget)
	defer cancel()
	dir, err := os.MkdirTemp(opts.tempRoot, "spoon-related-")
	if err != nil {
		result.Reason = "cannot create temporary Git repository"
		return
	}
	defer os.RemoveAll(dir)
	if opts.initialDepth == 0 {
		opts.initialDepth = initialFetchDepth
	}
	if opts.maxDepth == 0 {
		opts.maxDepth = relatedMaxCommits
	}
	if opts.maxBranches == 0 {
		opts.maxBranches = relatedMaxBranches
	}
	if opts.maxCommits == 0 {
		opts.maxCommits = relatedMaxCommits
	}
	if opts.maxScratchBytes == 0 {
		opts.maxScratchBytes = relatedMaxScratchBytes
	}
	runner := relatedGitRunner{dir: dir, allowFile: opts.urls != nil, maxScratchBytes: opts.maxScratchBytes}
	if _, err = runner.run(ctx, 1<<20, "init", "--bare", "--template=", "."); err != nil {
		result.Reason = err.Error()
		return
	}
	stopMonitor := monitorRelatedScratch(ctx, cancel, dir, opts.maxScratchBytes)
	defer func() {
		if stopMonitor() {
			result.Reason = "scratch_space_limit"
		}
	}()
	upstreamDefault := req.UpstreamDefault
	if upstreamDefault == "" {
		upstreamDefault = req.BaselineBranch
	}
	repos := []*relatedGitRepo{
		{name: req.Upstream, remote: "upstream", preferred: upstreamDefault},
		{name: req.Candidate, remote: "candidate", preferred: req.CandidateDefault},
	}
	if req.Compare && req.Baseline != req.Upstream {
		repos = append(repos, &relatedGitRepo{name: req.Baseline, remote: "baseline", preferred: req.BaselineBranch, onlyBranch: req.BaselineBranch})
	}
	for _, repo := range repos {
		url := "https://github.com/" + repo.name + ".git"
		if opts.urls != nil {
			url = opts.urls[repo.name]
			if url == "" {
				result.Reason = "missing fixture repository"
				return
			}
		}
		if err = repo.prepare(ctx, runner, url, opts.maxBranches); err != nil {
			result.Reason = err.Error()
			return
		}
	}
	if req.Expected != nil && !relatedWitnessCurrent(req.Expected, req, repos[0], repos[1]) {
		result.Reason = "witness_heads_changed"
		result.Invalidated = true
		return
	}
	if len(repos[0].tips) == 0 || len(repos[1].tips) == 0 {
		result.Status = "unrelated"
		result.Reason = "empty_branch_inventory"
		return
	}
	for depth := opts.initialDepth; ; depth = min(depth*4, opts.maxDepth) {
		for _, repo := range repos {
			if err = repo.fetch(ctx, runner, depth); err != nil {
				result.Reason = err.Error()
				return
			}
		}
		upstream, err := readRelatedGraph(ctx, runner, repos[0].tips, opts.maxCommits)
		if err != nil {
			result.Reason = err.Error()
			return
		}
		candidate, err := readRelatedGraph(ctx, runner, repos[1].tips, opts.maxCommits)
		if err != nil {
			result.Reason = err.Error()
			return
		}
		if result.Evidence == nil {
			result.Evidence = relatedWitness(req, repos[0].tips, repos[1].tips, upstream, candidate)
			if result.Evidence != nil {
				result.Evidence.ObservedAt = started.UTC()
			}
		}
		if result.Evidence != nil && !req.Compare {
			result.Reason = ""
			return
		}
		if result.Evidence != nil {
			baseline := repos[0]
			if len(repos) == 3 {
				baseline = repos[2]
			}
			comparison, reason, retry, err := relatedCompare(ctx, runner, req, baseline, repos[1], opts.maxCommits)
			if err != nil {
				result.Reason = err.Error()
				return
			}
			if comparison != nil {
				result.T2 = comparison
				result.Reason = ""
				return
			}
			result.Reason = reason
			if !retry {
				return
			}
		} else if upstream.complete && candidate.complete {
			if repos[0].complete && repos[1].complete {
				result.Status = "unrelated"
				result.Reason = "no_shared_ancestor"
			} else {
				result.Reason = "branch_limit"
			}
			return
		}
		if depth >= opts.maxDepth {
			if result.Reason == "" {
				result.Reason = "history_limit"
			}
			return
		}
		if ctx.Err() != nil {
			result.Reason = ctx.Err().Error()
			return
		}
	}
}

func validRelatedFullName(name string) bool {
	parts := strings.Split(name, "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, "-") {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return false
			}
		}
	}
	return true
}

type relatedGitRunner struct {
	dir             string
	allowFile       bool
	maxScratchBytes int64
}

// Keep Buffer named: a promoted ReadFrom would bypass Write and its limit.
type relatedLimitedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
	cancel   context.CancelFunc
}

func (b *relatedLimitedBuffer) Len() int      { return b.buffer.Len() }
func (b *relatedLimitedBuffer) Bytes() []byte { return b.buffer.Bytes() }

func (b *relatedLimitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		b.exceeded = true
		if b.cancel != nil {
			b.cancel()
		}
		return 0, fmt.Errorf("git output exceeds %d bytes", b.limit)
	}
	return b.buffer.Write(p)
}

func (r relatedGitRunner) run(ctx context.Context, limit int, args ...string) ([]byte, error) {
	if !relatedGitSupported {
		return nil, fmt.Errorf("local_git_platform_unsupported")
	}
	if r.maxScratchBytes > 0 && relatedScratchExceeded(r.dir, r.maxScratchBytes) {
		return nil, fmt.Errorf("scratch_space_limit")
	}
	argv := []string{"-c", "credential.helper=", "-c", "core.askPass=", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "gc.auto=0", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "http.followRedirects=false"}
	if r.allowFile {
		argv = append(argv, "-c", "protocol.file.allow=always")
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "git", append(argv, args...)...)
	cmd.Dir = r.dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.dir, "XDG_CONFIG_HOME=" + r.dir, "LANG=C", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1"}
	cmd.WaitDelay = 10 * time.Second
	stopHelpers := prepareRelatedGitProcess(cmd)
	stdout := relatedLimitedBuffer{limit: limit, cancel: cancel}
	stderr := relatedLimitedBuffer{limit: 64 << 10, cancel: cancel}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if err := stopHelpers(); err != nil {
		return nil, fmt.Errorf("cannot stop Git helpers: %w", err)
	}
	if err := runErr; err != nil {
		if stdout.exceeded || stderr.exceeded {
			return nil, fmt.Errorf("output_limit")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Git stderr can contain remote content; report the operation and exit only.
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	if r.maxScratchBytes > 0 && relatedScratchExceeded(r.dir, r.maxScratchBytes) {
		return nil, fmt.Errorf("scratch_space_limit")
	}
	return stdout.Bytes(), nil
}

func relatedScratchExceeded(dir string, limit int64) bool {
	var size int64
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			size += info.Size()
			if size > limit {
				return fs.SkipAll
			}
		}
		return nil
	})
	return err != nil || size > limit
}

type relatedGitTip struct{ branch, sha string }
type relatedGitRepo struct {
	advertised                          map[string]string
	name, remote, preferred, onlyBranch string
	tips                                []relatedGitTip
	complete                            bool
}

func (r *relatedGitRepo) prepare(ctx context.Context, runner relatedGitRunner, url string, maxBranches int) error {
	if _, err := runner.run(ctx, 1<<20, "remote", "add", r.remote, url); err != nil {
		return err
	}
	output, err := runner.run(ctx, 1<<20, "ls-remote", "--heads", "--", r.remote)
	if err != nil {
		return err
	}
	r.advertised = make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue
		}
		sha, ref, ok := strings.Cut(line, "\t")
		if !ok || !validRelatedSHA(sha) || !strings.HasPrefix(ref, "refs/heads/") {
			return fmt.Errorf("invalid advertised branch")
		}
		branch := strings.TrimPrefix(ref, "refs/heads/")
		r.advertised[branch] = sha
		if r.onlyBranch == "" || branch == r.onlyBranch {
			r.tips = append(r.tips, relatedGitTip{branch, sha})
		}
	}
	sort.Slice(r.tips, func(i, j int) bool {
		if r.tips[i].branch == r.preferred {
			return true
		}
		if r.tips[j].branch == r.preferred {
			return false
		}
		return r.tips[i].branch < r.tips[j].branch
	})
	r.complete = len(r.tips) <= maxBranches
	if !r.complete {
		r.tips = r.tips[:maxBranches]
	}
	return nil
}
func (r *relatedGitRepo) fetch(ctx context.Context, runner relatedGitRunner, depth int) error {
	if len(r.tips) == 0 {
		return nil
	}
	args := []string{"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", "--filter=blob:none", "--depth=" + strconv.Itoa(depth), "--", r.remote}
	for i, t := range r.tips {
		args = append(args, "+"+t.sha+":refs/heads/"+r.remote+"/"+strconv.Itoa(i))
	}
	_, err := runner.run(ctx, 1<<20, args...)
	return err
}
func validRelatedSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type relatedGitGraph struct {
	parents  map[string][]string
	complete bool
}

func readRelatedGraph(ctx context.Context, runner relatedGitRunner, tips []relatedGitTip, maxCommits int) (relatedGitGraph, error) {
	g := relatedGitGraph{parents: make(map[string][]string), complete: true}
	if len(tips) == 0 {
		return g, nil
	}
	args := []string{"rev-list", "--parents", "--max-count=" + strconv.Itoa(maxCommits+1)}
	for _, tip := range tips {
		args = append(args, tip.sha)
	}
	args = append(args, "--")
	out, err := runner.run(ctx, relatedMaxGraphBytes, args...)
	if err != nil {
		return g, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(g.parents) == maxCommits {
			g.complete = false
			break
		}
		g.parents[fields[0]] = fields[1:]
	}
	var shallow []byte
	file, err := os.Open(filepath.Join(runner.dir, "shallow"))
	if err == nil {
		defer file.Close()
		shallow, err = io.ReadAll(io.LimitReader(file, relatedMaxGraphBytes+1))
		if err != nil {
			return g, err
		}
		if len(shallow) > relatedMaxGraphBytes {
			return g, fmt.Errorf("shallow boundary metadata exceeds limit")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return g, err
	}
	for _, sha := range strings.Fields(string(shallow)) {
		if _, exists := g.parents[sha]; exists {
			g.complete = false
			break
		}
	}
	return g, nil
}

func (g relatedGitGraph) witnesses(tips []relatedGitTip) map[string]relatedGitTip {
	seen := make(map[string]relatedGitTip, len(g.parents))
	for _, tip := range tips {
		todo := []string{tip.sha}
		for len(todo) > 0 {
			sha := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if _, ok := seen[sha]; ok {
				continue
			}
			parents, ok := g.parents[sha]
			if !ok {
				continue
			}
			seen[sha] = tip
			todo = append(todo, parents...)
		}
	}
	return seen
}
func relatedWitness(req relatedGitRequest, upstreamTips, candidateTips []relatedGitTip, upstream, candidate relatedGitGraph) *forge.RelationshipEvidence {
	up := upstream.witnesses(upstreamTips)
	cand := candidate.witnesses(candidateTips)
	common := ""
	for sha := range up {
		if _, ok := cand[sha]; ok && (common == "" || sha < common) {
			common = sha
		}
	}
	if common == "" {
		return nil
	}
	u, c := up[common], cand[common]
	return &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: req.Upstream, CandidateRepo: req.Candidate, UpstreamBranch: u.branch, CandidateBranch: c.branch, UpstreamHeadSHA: u.sha, CandidateHeadSHA: c.sha, CommonAncestorSHA: common, VerifiedAt: time.Now().UTC()}
}
func relatedWitnessCurrent(e *forge.RelationshipEvidence, req relatedGitRequest, upstream, candidate *relatedGitRepo) bool {
	return e.UpstreamRepo == req.Upstream && e.CandidateRepo == req.Candidate &&
		upstream.advertised[e.UpstreamBranch] == e.UpstreamHeadSHA &&
		candidate.advertised[e.CandidateBranch] == e.CandidateHeadSHA
}

func relatedCompare(ctx context.Context, runner relatedGitRunner, req relatedGitRequest, baseline, candidate *relatedGitRepo, maxCommits int) (*forge.T2Data, string, bool, error) {
	var upstream relatedGitTip
	for _, tip := range baseline.tips {
		if tip.branch == req.BaselineBranch {
			upstream = tip
			break
		}
	}
	if upstream.sha == "" {
		return nil, "baseline_branch_unavailable", false, nil
	}
	upGraph, err := readRelatedGraph(ctx, runner, []relatedGitTip{upstream}, maxCommits)
	if err != nil {
		return nil, "", false, err
	}
	// shortcut: require complete histories; optimize shallow proofs only with merge-DAG fixtures.
	if !upGraph.complete {
		return nil, "incomplete_comparison_history", true, nil
	}
	divergence := forge.ForkDivergence{Resolved: true}
	incomplete := false
	for _, tip := range candidate.tips {
		graph, err := readRelatedGraph(ctx, runner, []relatedGitTip{tip}, maxCommits)
		if err != nil {
			return nil, "", false, err
		}
		if !graph.complete {
			incomplete = true
			continue
		}
		common := false
		for sha := range graph.parents {
			if _, ok := upGraph.parents[sha]; ok {
				common = true
				break
			}
		}
		if !common {
			continue
		}
		ahead, behind := 0, 0
		for sha := range graph.parents {
			if _, ok := upGraph.parents[sha]; !ok {
				ahead++
			}
		}
		for sha := range upGraph.parents {
			if _, ok := graph.parents[sha]; !ok {
				behind++
			}
		}
		if tip.branch == req.CandidateDefault {
			divergence.Default = forge.BranchDivergence{Name: tip.branch, TipSHA: tip.sha, AheadBy: ahead, BehindBy: behind}
			if ahead > 0 {
				break
			}
			continue
		}
		if ahead == 0 {
			continue
		}
		output, err := runner.run(ctx, 128, "show", "-s", "--format=%ct", tip.sha, "--")
		if err != nil {
			return nil, "", false, err
		}
		seconds, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64)
		if err != nil {
			return nil, "", false, err
		}
		divergence.Sides = append(divergence.Sides, forge.BranchDivergence{Name: tip.branch, TipSHA: tip.sha, AheadBy: ahead, BehindBy: behind, TipCommittedAt: time.Unix(seconds, 0)})
	}
	selection := forge.SelectDivergentBranch(divergence)
	selected := relatedGitTip{branch: selection.Branch, sha: selection.TipSHA}
	selectedAhead, selectedBehind := selection.Ahead, selection.Behind
	if incomplete && (selected.branch != req.CandidateDefault || selectedAhead == 0) {
		return nil, "incomplete_comparison_history", true, nil
	}
	if !candidate.complete && (selected.branch != req.CandidateDefault || selectedAhead == 0) {
		return nil, "branch_limit", false, nil
	}
	if selected.sha == "" {
		return nil, "no_ancestor_with_selected_baseline", false, nil
	}
	bases, err := runner.run(ctx, 1<<20, "merge-base", "--all", upstream.sha, selected.sha)
	if err != nil {
		return nil, "", false, err
	}
	fields := strings.Fields(string(bases))
	if len(fields) != 1 {
		return nil, "multiple_merge_bases", false, nil
	}
	base := fields[0]
	diff, err := runner.run(ctx, maxDiffBytes, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--full-index", base, selected.sha, "--")
	if err != nil {
		return nil, "", false, err
	}
	diffs, err := unidiff.Parse(bytes.NewReader(diff), maxPatchBytes)
	if err != nil {
		return nil, "", false, err
	}
	for i := range diffs {
		if diffs[i].PatchSource == unidiff.PatchSourceComplete {
			diffs[i].PatchSource = "local_git"
		}
	}
	metadata, err := runner.run(ctx, relatedMaxMetadataBytes, "log", "-z", "--format=%H%x00%ae%x00%aI%x00%B", upstream.sha+".."+selected.sha, "--")
	if err != nil {
		return nil, "", false, err
	}
	commits, err := parseRelatedCommits(metadata)
	if err != nil {
		return nil, "", false, err
	}
	if len(commits) != selectedAhead {
		return nil, "incomplete_commit_metadata", false, nil
	}
	t2 := &forge.T2Data{Performed: true, AheadCount: selectedAhead, BehindCount: selectedBehind, ComparedBranch: selected.branch, BaseSHA: base, HeadSHA: selected.sha, Diffs: diffs, Commits: commits, FilesComplete: true, CompareSource: "local_git", BaselineRepo: req.Baseline, BaselineBranch: req.BaselineBranch, UpstreamHeadSHA: upstream.sha}
	if selected.branch != req.CandidateDefault {
		t2.IsBranchWork = true
		t2.ActiveBranch = selected.branch
	}
	for _, d := range diffs {
		t2.TotalAdditions += d.Additions
		t2.TotalDeletions += d.Deletions
	}
	t2.MNA = computeMNAFromDiffs(diffs)
	t2.FeatureCommitRatio = featureCommitRatio(commits)
	return t2, "", false, nil
}
func parseRelatedCommits(data []byte) ([]forge.AheadCommit, error) {
	if len(data) == 0 {
		return nil, nil
	}
	fields := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	if len(fields)%4 != 0 {
		return nil, fmt.Errorf("invalid Git commit metadata framing")
	}
	commits := make([]forge.AheadCommit, 0, len(fields)/4)
	for i := 0; i < len(fields); i += 4 {
		if !validRelatedSHA(fields[i]) {
			return nil, fmt.Errorf("invalid Git commit identity")
		}
		ts, err := time.Parse(time.RFC3339, fields[i+2])
		if err != nil {
			return nil, fmt.Errorf("invalid Git commit timestamp")
		}
		commits = append(commits, forge.AheadCommit{SHA: fields[i], AuthorEmail: fields[i+1], Timestamp: ts, Message: fields[i+3]})
	}
	return commits, nil
}

// The returned stop joins the monitor before its scratch directory can be removed.
func monitorRelatedScratch(ctx context.Context, cancel context.CancelFunc, dir string, limit int64) func() bool {
	done, stopped := make(chan struct{}), make(chan struct{})
	exceeded := false
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if relatedScratchExceeded(dir, limit) {
					exceeded = true
					cancel()
					return
				}
			}
		}
	}()
	return func() bool { close(done); <-stopped; return exceeded }
}
