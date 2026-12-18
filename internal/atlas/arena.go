package atlas

import (
	"context"
	"os"
)

type ArenaResult struct {
	Patch  string `json:"patch"`
	Status string `json:"status"`
}

// ArenaPreflight checks candidate patches independently against a baseline.
// It deliberately stops before build or benchmark execution.
func ArenaPreflight(ctx context.Context, repo string, patches []string) []ArenaResult {
	out := make([]ArenaResult, 0, len(patches))
	for _, path := range patches {
		body, err := os.ReadFile(path)
		status := "invalid"
		if err == nil {
			if ApplyCheck(ctx, repo, string(body)) {
				status = "clean"
			} else {
				status = "conflict"
			}
		}
		out = append(out, ArenaResult{Patch: path, Status: status})
	}
	return out
}
