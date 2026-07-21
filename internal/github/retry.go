package github

import (
	"context"
	"errors"
	"time"
)

// doWithRetry executes fn; if it returns a *RateLimitError whose wait is within
// c.maxRateWait, it sleeps (ctx-aware) until the reset / Retry-After and retries
// once. If the required wait exceeds the cap, it returns the error unchanged so
// the caller surfaces a rate_limited result — fail-fast on a long primary-limit
// exhaustion, transparently absorb short secondary-limit blips.
func (c *Client) doWithRetry(ctx context.Context, fn func() error) error {
	err := fn()
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		return err
	}
	wait := time.Duration(rl.RetryAfterSeconds()) * time.Second
	if wait <= 0 || wait > c.maxRateWait {
		return err // beyond cap (or unknown) → surface it
	}
	if serr := c.sleepFn(ctx, wait); serr != nil {
		return serr
	}
	return fn() // single retry
}

// doWithBackendRetry is doWithRetry with the identity chosen per attempt. The
// dispatch has to live inside the retried closure: an attempt that hits a rate
// limit disables the identity it used, so re-running against a backend
// captured outside would retry the one backend already known to be exhausted
// and never reach the healthy ones.
func (c *Client) doWithBackendRetry(ctx context.Context, fn func(*backend) error) error {
	return c.doWithRetry(ctx, func() error {
		b, err := c.pool.nextBackend(time.Now())
		if err != nil {
			return err
		}
		return fn(b)
	})
}
