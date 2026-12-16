package main

import (
	"context"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	gh "github.com/svnbjrn/spoon/internal/github"
)

// Only successful commands get trailers. In particular, do not write a second
// envelope after a machine-readable error or add a row to a CSV stream.
func withRateLimitTrailer(stderr io.Writer, run func(context.Context) int) int {
	ctx := gh.WithRateLimitObservations(context.Background())
	code := run(ctx)
	emitRateLimitTrailer(stderr, code, gh.ObservedRateLimits(ctx))
	return code
}

func emitRateLimitTrailer(stderr io.Writer, code int, observed map[string]gh.RateLimit) {
	if code != 0 {
		return
	}
	for _, resource := range slices.Sorted(maps.Keys(observed)) {
		rl := observed[resource]
		_ = agentio.WriteNDJSON(stderr, map[string]any{"rate_limit": map[string]any{
			"resource": resource, "limit": rl.Limit, "remaining": rl.Remaining, "reset": rl.Reset.UTC().Format(time.RFC3339),
		}})
	}
}
