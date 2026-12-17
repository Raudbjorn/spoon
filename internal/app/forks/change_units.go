// Package forks contains use-case projections for fork analysis.
package forks

import (
	"strings"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

// SplitRepoArg parses the canonical owner/repository form used by fork
// commands. It rejects empty segments and extra separators instead of letting
// malformed input reach a provider adapter.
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
