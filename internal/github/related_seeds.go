package github

import (
	"context"
	"os"
	"sort"
	"time"
)

const (
	relatedSeedBudget = 30 * time.Second
	relatedSeedCount  = 4
)

type relatedSeedResult struct {
	SHAs       []string
	Incomplete bool
	Reason     string
}

func inspectRelatedSeeds(ctx context.Context, req relatedGitRequest) relatedSeedResult {
	return inspectRelatedSeedsWith(ctx, req, relatedGitOptions{})
}

// Search anchors are reachable commits, not evidence that another repository is related.
func inspectRelatedSeedsWith(ctx context.Context, req relatedGitRequest, opts relatedGitOptions) (result relatedSeedResult) {
	result.Incomplete = true
	if !relatedGitSupported {
		result.Reason = "local_git_platform_unsupported"
		return
	}
	if !validRelatedFullName(req.Upstream) {
		result.Reason = "invalid repository identity"
		return
	}
	budget := req.Budget
	if budget <= 0 || budget > relatedSeedBudget {
		budget = relatedSeedBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	dir, err := os.MkdirTemp(opts.tempRoot, "spoon-related-seeds-")
	if err != nil {
		result.Reason = "cannot create temporary Git repository"
		return
	}
	defer os.RemoveAll(dir)
	if opts.initialDepth <= 0 {
		opts.initialDepth = initialFetchDepth
	}
	if opts.maxDepth <= 0 {
		opts.maxDepth = relatedMaxCommits
	}
	if opts.maxBranches <= 0 {
		opts.maxBranches = relatedMaxBranches
	}
	if opts.maxCommits <= 0 {
		opts.maxCommits = relatedMaxCommits
	}
	if opts.maxScratchBytes <= 0 {
		opts.maxScratchBytes = relatedMaxScratchBytes
	}
	runner := relatedGitRunner{dir: dir, allowFile: opts.urls != nil, maxScratchBytes: opts.maxScratchBytes}
	if _, err := runner.run(ctx, 1<<20, "init", "--bare", "--template=", "."); err != nil {
		result.Reason = err.Error()
		return
	}
	stopMonitor := monitorRelatedScratch(ctx, cancel, dir, opts.maxScratchBytes)
	defer func() {
		if stopMonitor() {
			result.Incomplete, result.Reason = true, "scratch_space_limit"
		}
	}()
	repo := relatedGitRepo{name: req.Upstream, remote: "upstream", preferred: req.UpstreamDefault}
	cloneURL := "https://github.com/" + req.Upstream + ".git"
	if opts.urls != nil {
		cloneURL = opts.urls[req.Upstream]
		if cloneURL == "" {
			result.Reason = "missing fixture repository"
			return
		}
	}
	if err := repo.prepare(ctx, runner, cloneURL, opts.maxBranches); err != nil {
		result.Reason = err.Error()
		return
	}
	if len(repo.tips) == 0 {
		result.Incomplete, result.Reason = false, "empty_branch_inventory"
		return
	}
	graph := relatedGitGraph{}
	defer func() { result.SHAs = selectRelatedSeeds(graph, repo.tips) }()
	for depth := min(opts.initialDepth, opts.maxDepth); ; depth = min(depth*4, opts.maxDepth) {
		if err := repo.fetch(ctx, runner, depth); err != nil {
			result.Reason = err.Error()
			return
		}
		current, err := readRelatedGraph(ctx, runner, repo.tips, opts.maxCommits)
		if err != nil {
			result.Reason = err.Error()
			return
		}
		graph = current
		if graph.complete {
			roots := 0
			for _, parents := range graph.parents {
				if len(parents) == 0 {
					roots++
				}
			}
			result.Incomplete = !repo.complete || roots > relatedSeedCount
			if !repo.complete {
				result.Reason = "branch_limit"
			} else if roots > relatedSeedCount {
				result.Reason = "seed_limit"
			}
			return
		}
		if depth >= opts.maxDepth || len(graph.parents) >= opts.maxCommits {
			result.Reason = "history_limit"
			return
		}
	}
}

func selectRelatedSeeds(graph relatedGitGraph, tips []relatedGitTip) []string {
	var seeds []string
	seen := make(map[string]bool)
	add := func(sha string) {
		if len(seeds) < relatedSeedCount && validRelatedSHA(sha) && !seen[sha] {
			seeds = append(seeds, sha)
			seen[sha] = true
		}
	}
	// A shallow boundary only looks like a root; prioritize roots only in a complete graph.
	if graph.complete {
		var roots []string
		for sha, parents := range graph.parents {
			if len(parents) == 0 {
				roots = append(roots, sha)
			}
		}
		sort.Strings(roots)
		for _, sha := range roots {
			add(sha)
		}
	}
	for _, tip := range tips {
		var path []string
		for sha := tip.sha; sha != ""; {
			path = append(path, sha)
			parents := graph.parents[sha]
			if len(parents) == 0 || len(path) > len(graph.parents) {
				break
			}
			sha = parents[0]
		}
		for _, index := range []int{len(path) - 1, len(path) * 2 / 3, len(path) / 3, 0} {
			add(path[index])
		}
		if len(seeds) == relatedSeedCount {
			break
		}
	}
	return seeds
}
