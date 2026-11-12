package github

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

type searchReserveKey struct{}

// Explicit zero preserves existing callers that choose to consume the quota.
func withSearchReserve(ctx context.Context, reserve float64) context.Context {
	return context.WithValue(ctx, searchReserveKey{}, reserve)
}

func restResource(path string) apiResource {
	u, err := url.Parse(path)
	if err == nil {
		path = strings.TrimPrefix(u.Path, "/")
		path = strings.TrimPrefix(path, "api/v3/")
		if strings.HasPrefix(path, "search/") {
			return resourceSearch
		}
	}
	return resourceREST
}

func (c *Client) nextSearchBackend(reserve float64) (*backend, error) {
	var last error
	for range c.backends {
		b, err := c.pool.nextBackend(time.Now())
		if err != nil {
			return nil, err
		}
		if _, err := c.searchRequestState(b, reserve, false); err == nil {
			return b, nil
		} else {
			last = err
		}
	}
	if last == nil {
		last = &AllBackendsRejectedError{}
	}
	return nil, last
}

// searchRequestState checks each selected identity before limiter waits and
// each wire attempt, including retries. Claiming observed quota under the lock
// prevents concurrent requests from all consuming the same remaining point.
func (c *Client) searchRequestState(b *backend, reserve float64, claim bool) (*limiter, error) {
	c.pool.mu.Lock()
	defer c.pool.mu.Unlock()
	budget := &b.SearchBudget
	if budget.Limiter == nil {
		rpm := 10.0
		if c.authenticated {
			rpm = 30
		}
		budget.Limiter = newLimiterRPM(rpm, 1)
	}
	now := time.Now()
	if now.Before(b.SearchUntil) {
		return nil, &RateLimitError{ResetAt: b.SearchUntil, Remaining: budget.RateLimit.Remaining}
	}
	rl := &budget.RateLimit
	if rl.Limit > 0 {
		if !rl.Reset.IsZero() && !now.Before(rl.Reset) {
			rl.Remaining, rl.Used, rl.Reset = rl.Limit, 0, now.Add(time.Minute)
		}
		if reserve > 0 && rl.Remaining-1 < int(math.Ceil(float64(rl.Limit)*reserve)) {
			return nil, forge.ErrRateReserve
		}
		if rl.Remaining <= 0 {
			return nil, &RateLimitError{ResetAt: rl.Reset}
		}
		if claim {
			rl.Remaining--
			rl.Used++
		}
	}
	return budget.Limiter, nil
}

func (c *Client) updateSearchRateLimit(b *backend, headers http.Header) {
	c.pool.mu.Lock()
	defer c.pool.mu.Unlock()
	previous := b.SearchBudget.RateLimit
	updateRateLimitHeaders(&b.SearchBudget.RateLimit, headers)
	rl := &b.SearchBudget.RateLimit
	// Responses can finish out of order. Within one window, an older response
	// must not restore quota already reserved or consumed by another request.
	if previous.Limit > 0 && previous.Reset.Equal(rl.Reset) && previous.Remaining < rl.Remaining {
		rl.Remaining = previous.Remaining
	}
	if b.SearchBudget.Limiter != nil && rl.Limit > 0 {
		b.SearchBudget.Limiter.SetRPM(float64(rl.Limit))
	}
}
