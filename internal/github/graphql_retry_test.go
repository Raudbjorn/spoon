package github

import (
	"net/http"
	"testing"
	"time"

	ghAPI "github.com/cli/go-gh/v2/pkg/api"
)

func TestGraphQLRetryRotatesOnRateLimitWhenAnotherIdentityIsFree(t *testing.T) {
	now := time.Now()
	spent := &backend{Login: "spent", DisabledUntil: now.Add(time.Hour)}
	fresh := &backend{Login: "fresh"}
	c := &Client{pool: &backendPool{backends: []*backend{spent, fresh}}}

	rl := &RateLimitError{ResetAt: now.Add(time.Hour)}
	if !c.isRetryableGraphQLError(rl, now) {
		t.Fatal("a rate limit must be retryable while another identity is dispatchable")
	}
}

func TestGraphQLRetryGivesUpOnRateLimitWhenEveryIdentityIsSpent(t *testing.T) {
	now := time.Now()
	spent := &backend{Login: "spent", DisabledUntil: now.Add(time.Hour)}
	c := &Client{pool: &backendPool{backends: []*backend{spent}}}

	rl := &RateLimitError{ResetAt: now.Add(time.Hour)}
	if c.isRetryableGraphQLError(rl, now) {
		t.Fatal("with no dispatchable identity left the rate limit must surface")
	}
}

func TestGraphQLRetryStillCoversTransientServerErrors(t *testing.T) {
	now := time.Now()
	c := &Client{pool: &backendPool{backends: []*backend{{Login: "a"}}}}

	transient := &ghAPI.HTTPError{StatusCode: http.StatusBadGateway}
	if !c.isRetryableGraphQLError(transient, now) {
		t.Fatal("502 must stay retryable")
	}
	permanent := &ghAPI.HTTPError{StatusCode: http.StatusNotFound}
	if c.isRetryableGraphQLError(permanent, now) {
		t.Fatal("404 must not be retried")
	}
}
