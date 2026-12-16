package github

import (
	"context"
	"maps"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rateObservationKey struct{}

type rateObservations struct {
	mu         sync.Mutex
	byResource map[string]RateLimit
}

// WithRateLimitObservations starts a command-local record of actual API response
// headers. Keep it separate from the pool's estimated and aggregate budgets.
func WithRateLimitObservations(ctx context.Context) context.Context {
	return context.WithValue(ctx, rateObservationKey{}, &rateObservations{byResource: make(map[string]RateLimit)})
}

// ObservedRateLimits returns a snapshot with at most one response per resource.
func ObservedRateLimits(ctx context.Context) map[string]RateLimit {
	o, _ := ctx.Value(rateObservationKey{}).(*rateObservations)
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return maps.Clone(o.byResource)
}

func observeRateLimit(ctx context.Context, h http.Header) {
	o, _ := ctx.Value(rateObservationKey{}).(*rateObservations)
	if o == nil {
		return
	}
	// Never assemble partial observations from different responses or expose
	// arbitrary header strings in a machine-readable diagnostic.
	value := func(name string) string {
		if values := h.Values("X-RateLimit-" + name); len(values) == 1 {
			return values[0]
		}
		return ""
	}
	resource := value("Resource")
	switch resource {
	case "core", "search", "graphql":
	default:
		return
	}
	limit, err := strconv.Atoi(value("Limit"))
	if err != nil || limit <= 0 {
		return
	}
	remaining, err := strconv.Atoi(value("Remaining"))
	if err != nil || remaining < 0 || remaining > limit {
		return
	}
	reset, err := strconv.ParseInt(value("Reset"), 10, 64)
	const lastRFC3339Second = 253402300799 // 9999-12-31T23:59:59Z
	if err != nil || reset <= 0 || reset > lastRFC3339Second {
		return
	}
	rl := RateLimit{Limit: limit, Remaining: remaining, Reset: time.Unix(reset, 0).UTC()}
	o.mu.Lock()
	defer o.mu.Unlock()
	// Responses can arrive out of order. Keep one complete sample, preferring
	// the newest observed window and then the lowest remaining count.
	prev, ok := o.byResource[resource]
	if !ok || rl.Reset.After(prev.Reset) || (rl.Reset.Equal(prev.Reset) && rl.Remaining < prev.Remaining) {
		o.byResource[resource] = rl
	}
}
