package github

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	ghAPI "github.com/cli/go-gh/v2/pkg/api"
)

// A rejection carries the same X-RateLimit-* headers a success does. Ignoring
// them leaves the backend advertising its pre-exhaustion budget, so Headroom()
// keeps reporting capacity that is already spent.
func TestRateLimitHeadersAreHarvestedFromARejection(t *testing.T) {
	b := &backend{Login: "A", REST: newBudget()}
	b.REST.RateLimit = RateLimit{Limit: 5000, Remaining: 4321}
	c := &Client{pool: &backendPool{backends: []*backend{b}}, backends: []*backend{b}}

	h := http.Header{}
	h.Set("X-RateLimit-Limit", "5000")
	h.Set("X-RateLimit-Remaining", "0")
	h.Set("X-RateLimit-Used", "5000")
	h.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))

	c.absorbRateLimitError(b, &ghAPI.HTTPError{StatusCode: http.StatusForbidden, Headers: h})

	if got := b.REST.RateLimit.Remaining; got != 0 {
		t.Errorf("Remaining = %d, want 0 (headers from the rejection were ignored)", got)
	}
	if got := b.REST.RateLimit.Used; got != 5000 {
		t.Errorf("Used = %d, want 5000", got)
	}
}

// A non-HTTP error carries no headers and must leave the budget untouched.
func TestAbsorbRateLimitErrorIgnoresNonHTTPErrors(t *testing.T) {
	b := &backend{Login: "A", REST: newBudget()}
	b.REST.RateLimit = RateLimit{Limit: 5000, Remaining: 4321}
	c := &Client{pool: &backendPool{backends: []*backend{b}}, backends: []*backend{b}}

	c.absorbRateLimitError(b, errSentinel{})

	if got := b.REST.RateLimit.Remaining; got != 4321 {
		t.Errorf("Remaining = %d, want it untouched at 4321", got)
	}
}

type errSentinel struct{}

func (errSentinel) Error() string { return "boom" }
