package github

import (
	"context"
	"fmt"

	"github.com/svnbjrn/spoon/internal/forge"
)

// commitFilesResponse mirrors the files section of GitHub's single-commit
// endpoint (GET /repos/{owner}/{repo}/commits/{sha}).
type commitFilesResponse struct {
	Files []struct {
		Filename  string `json:"filename"`
		Additions int    `json:"additions"`
		Deletions int    `json:"deletions"`
	} `json:"files"`
}

// CommitFiles returns the per-file change stats of a single commit. The
// response is immutable for a given SHA.
//
// Returns (nil, nil) on 404 (commit gone) or 403 (private / per-resource
// rate limit) — callers should treat both as "unavailable, not broken",
// mirroring FetchReadme.
//
// Gated by the caller: one REST call per commit, so callers must cap how
// many commits they ask about. CommitFiles itself does NOT check headroom.
func (c *Client) CommitFiles(ctx context.Context, owner, repo, sha string) ([]forge.FileDiff, error) {
	if sha == "" {
		return nil, nil
	}
	var r commitFilesResponse
	path := fmt.Sprintf("repos/%s/%s/commits/%s", owner, repo, sha)
	if err := c.Get(ctx, path, &r); err != nil {
		if isNotFound(err) || isForbidden(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]forge.FileDiff, 0, len(r.Files))
	for _, f := range r.Files {
		if f.Filename == "" {
			continue
		}
		out = append(out, forge.FileDiff{
			Path:      f.Filename,
			Additions: f.Additions,
			Deletions: f.Deletions,
		})
	}
	return out, nil
}
