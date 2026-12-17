package forks

import (
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

// FileDiffsJSON renders diff records for machine-readable fork output.
func FileDiffsJSON(files []forge.FileDiff) []map[string]any {
	out := make([]map[string]any, 0, len(files))
	for _, file := range files {
		var patch any
		if file.Patch != "" {
			patch = file.Patch
		}
		out = append(out, map[string]any{
			"path": file.Path, "previousPath": file.PreviousPath, "status": file.Status,
			"additions": file.Additions, "deletions": file.Deletions,
			"patch": patch, "patchSource": file.PatchSource,
		})
	}
	return out
}

func VisibilityJSON(r forksops.Result) map[string]any {
	visibility := r.Visibility
	if visibility.Status == "" {
		visibility = forksops.DeriveVisibility(r)
	}
	out := map[string]any{"status": string(visibility.Status)}
	if len(visibility.Reasons) > 0 {
		out["reasons"] = append([]string(nil), visibility.Reasons...)
	}
	return out
}

func DegradedJSON(r forksops.Result) []map[string]any {
	degraded := r.Degraded
	if len(degraded) == 0 {
		degraded = forksops.CollectDegradedStages(r)
	}
	if len(degraded) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(degraded))
	for _, d := range degraded {
		out = append(out, map[string]any{"stage": d.Stage, "reason": d.Reason})
	}
	return out
}

func TouchingJSON(t forksops.TouchMatch) map[string]any {
	out := map[string]any{"status": string(t.Status), "partial": t.Partial}
	if t.Reason != "" {
		out["reason"] = t.Reason
	}
	if t.Status == forksops.TouchMatched {
		out["impact"] = t.Impact
		out["centrality_method"] = t.CentralityMethod
	}
	if len(t.Files) > 0 {
		files := make([]map[string]any, 0, len(t.Files))
		for _, f := range t.Files {
			files = append(files, map[string]any{
				"path": f.Path, "previousPath": f.PreviousPath, "status": f.Status,
				"additions": f.Additions, "deletions": f.Deletions, "pattern": f.Pattern,
				"centrality": f.Centrality,
			})
		}
		out["files"] = files
	}
	return out
}

func MomentumJSON(momentum forksops.MomentumInfo) map[string]any {
	if momentum.Status == "" {
		momentum.Status = forksops.MomentumUnknown
	}
	return map[string]any{
		"status":           string(momentum.Status),
		"starsDelta30d":    momentum.StarsDelta30d,
		"subForksDelta30d": momentum.SubForksDelta30d,
		"observedDays":     momentum.ObservedDays,
	}
}
