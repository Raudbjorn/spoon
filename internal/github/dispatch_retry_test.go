package github

import (
	"context"
	"testing"
	"time"
)

func noSleep(context.Context, time.Duration) error { return nil }

// A rate-limited attempt disables the identity it used. The retry must pick a
// fresh identity from the pool — retrying the exhausted one wastes the whole
// point of configuring several tokens.
func TestRetryDispatchesToAnotherBackendAfterRateLimit(t *testing.T) {
	a, b := &backend{Login: "A"}, &backend{Login: "B"}
	pool := &backendPool{backends: []*backend{a, b}}
	c := &Client{pool: pool, maxRateWait: time.Minute, sleepFn: noSleep}

	var seen []string
	err := c.doWithBackendRetry(context.Background(), func(bk *backend) error {
		seen = append(seen, bk.Login)
		if bk.Login != "A" {
			return nil
		}
		rl := &RateLimitError{ResetAt: time.Now().Add(5 * time.Second)}
		pool.disableUntil(bk, rl.ResetAt, false)
		return rl
	})
	if err != nil {
		t.Fatalf("retry should have succeeded on the second identity, got: %v", err)
	}
	if len(seen) != 2 {
		t.Fatalf("expected two dispatches, got %v", seen)
	}
	if seen[0] == seen[1] {
		t.Fatalf("retry reused the rate-limited identity %q; it must redispatch", seen[0])
	}
}

// With a single identity the behaviour is unchanged: the error surfaces.
func TestRetrySurfacesRateLimitWhenNoOtherBackendExists(t *testing.T) {
	only := &backend{Login: "only"}
	pool := &backendPool{backends: []*backend{only}}
	c := &Client{pool: pool, maxRateWait: time.Minute, sleepFn: noSleep}

	err := c.doWithBackendRetry(context.Background(), func(bk *backend) error {
		rl := &RateLimitError{ResetAt: time.Now().Add(5 * time.Second)}
		pool.disableUntil(bk, rl.ResetAt, false)
		return rl
	})
	if err == nil {
		t.Fatal("expected the rate-limit error to surface")
	}
}
