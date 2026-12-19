// Package forks contains use-case projections for fork analysis.
package forks

import (
	"strings"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

// SplitRepoArg splits an "owner/repo" argument the way repos are actually keyed:
// the repo is the LAST path segment and the owner is everything before it, joined
// by "/". That matches forge.ParseRepoURL (detect.go: `owner = strings.Join(
// parts[:len(parts)-1], "/")`), which is what wrote the owner and name into the
// store in the first place.
//
// Splitting on the first slash instead — as an earlier version did — disagreed with that on
// every nested path, so a GitLab subgroup repo silently matched nothing:
// "group/subgroup/repo" became owner "group", name "subgroup/repo", while the
// stored row had owner "group/subgroup", name "repo". Nested GitLab groups are a
// supported input (see forge.ParseRepoURL's doc comment), so rejecting multi-slash
// arguments outright would drop a real capability rather than fix the mismatch.
//
// Any malformed shape — no slash, or an empty segment anywhere — returns ("", "").
// Callers all treat an empty owner or repo as bad input, so one sentinel covers
// leading, trailing and doubled slashes without each caller re-checking.
func SplitRepoArg(s string) (owner, repo string) {
	if strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "//") {
		return "", ""
	}
	cut := strings.LastIndexByte(s, '/')
	if cut < 0 {
		return "", ""
	}
	return s[:cut], s[cut+1:]
}

// ChangeUnits projects the comparison evidence of one fork into the compact
// legacy changeUnits record. Keeping this projection outside cmd/spn makes the
// CLI a transport concern and gives non-CLI callers a stable use-case API.
func ChangeUnits(r forksops.Result, seed string) map[string]any {
	result := atlas.Result{Units: []atlas.Unit{}}
	root := r.Lineage.NetworkRoot
	if r.Fork.IsRelated() && r.T2 != nil {
		root = r.T2.BaselineRepo
	}
	if root == "" {
		root = r.Fork.SourceFullPath
	}
	out := map[string]any{"version": "v0", "seed": seed, "upstream": root, "fork": r.Fork.ID}
	t := r.T2
	if t == nil || !t.Performed {
		result.Unknown = append(result.Unknown, atlas.Gap{Reason: "comparison unavailable"})
	} else {
		out["branch"], out["base"], out["head"] = t.ComparedBranch, t.BaseSHA, t.HeadSHA
		if r.T2FilesUnfetched || len(t.Diffs) == 0 && (t.TotalAdditions > 0 || t.TotalDeletions > 0) {
			result.Unknown = append(result.Unknown, atlas.Gap{Reason: "file evidence unavailable"})
		} else {
			result = atlas.Slice(t.Diffs)
		}
		if t.IsFilesTruncated() {
			result.Unknown = append(result.Unknown, atlas.Gap{Reason: "file list truncated"})
		}
		if t.PatchSkipReason != "" {
			result.Unknown = append(result.Unknown, atlas.Gap{Reason: t.PatchSkipReason})
		}
		if t.HeadSHA == "" || t.BaseSHA == "" || t.ComparedBranch == "" || root == "" || r.Fork.ID == "" {
			result.Unknown = append(result.Unknown, atlas.Gap{Reason: "incomplete comparison identity"})
		}
	}
	out["units"] = result.Units
	out["complete"] = len(result.Unknown) == 0
	if len(result.Unknown) > 0 {
		out["unknown"] = result.Unknown
	}
	return out
}
