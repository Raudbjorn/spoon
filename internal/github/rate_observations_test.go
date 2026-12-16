package github

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func observationHeaders(resource, remaining string, reset int64) http.Header {
	h := http.Header{}
	h.Set("X-RateLimit-Resource", resource)
	h.Set("X-RateLimit-Limit", "60")
	h.Set("X-RateLimit-Remaining", remaining)
	h.Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
	return h
}

func TestRateObservationsHTTP(t *testing.T) {
	reset := time.Now().Add(time.Hour).Unix()
	calls := 0
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		resource := "core"
		if req.Method == "POST" {
			resource = "graphql"
		} else if strings.Contains(req.URL.Path, "search/") {
			resource = "search"
		}
		return &http.Response{StatusCode: http.StatusOK, Header: observationHeaders(resource, strconv.Itoa(calls), reset), Body: io.NopCloser(strings.NewReader(`{"data":{"viewer":{"login":"test"}}}`)), Request: req}, nil
	})
	rc, err := newRESTClient("", transport)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithRateLimitObservations(t.Context())
	for _, path := range []string{"repos/a/b", "search/repositories"} {
		resp, err := restGet(ctx, rc, path, "")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	var query struct{ Viewer struct{ Login string } }
	if err := newGraphQLClient("fixture", defaultHost, transport).Query(ctx, &query, nil); err != nil {
		t.Fatal(err)
	}
	got := ObservedRateLimits(ctx)
	if len(got) != 3 || got["core"].Remaining != 1 || got["search"].Remaining != 2 || got["graphql"].Remaining != 3 || calls != 3 {
		t.Fatalf("observations %v after %d requests", got, calls)
	}
	if len(ObservedRateLimits(t.Context())) != 0 || len(ObservedRateLimits(WithRateLimitObservations(ctx))) != 0 {
		t.Fatal("leaked observations into another command")
	}
}

func TestRateObservationsRequireCompleteHeaders(t *testing.T) {
	reset := time.Now().Add(time.Hour).Unix()
	ctx := WithRateLimitObservations(t.Context())
	for _, bad := range []struct{ field, value string }{
		{"Resource", ""}, {"Resource", "untrusted"}, {"Remaining", ""}, {"Remaining", "NaN"}, {"Remaining", "-1"}, {"Remaining", "61"}, {"Limit", "0"}, {"Reset", "0"}, {"Reset", "999999999999999999"},
	} {
		h := observationHeaders("core", "0", reset)
		h.Set("X-RateLimit-"+bad.field, bad.value)
		observeRateLimit(ctx, h)
		if got := ObservedRateLimits(ctx); len(got) != 0 {
			t.Fatalf("accepted invalid %v as %v", bad, got)
		}
	}
}
func TestRateObservationsConcurrent(t *testing.T) {
	ctx := WithRateLimitObservations(context.Background())
	reset := time.Now().Add(time.Hour).Unix()
	var wg sync.WaitGroup
	for i := range 60 {
		wg.Go(func() {
			observeRateLimit(ctx, observationHeaders("core", strconv.Itoa(i), reset))
			_ = ObservedRateLimits(ctx)
		})
	}
	wg.Wait()
	got := ObservedRateLimits(ctx)["core"]
	if got.Remaining != 0 || got.Limit != 60 || got.Reset.Unix() != reset {
		t.Fatalf("out of order responses restored quota: %+v", got)
	}
}

func TestRateObservationsWindowRollover(t *testing.T) {
	ctx := WithRateLimitObservations(t.Context())
	current := time.Now().UTC().Truncate(time.Second)
	next := current.Add(time.Hour)

	observeRateLimit(ctx, observationHeaders("core", "0", current.Unix()))
	observeRateLimit(ctx, observationHeaders("core", "59", next.Unix()))
	want := RateLimit{Limit: 60, Remaining: 59, Reset: next}
	if got := ObservedRateLimits(ctx)["core"]; got != want {
		t.Fatalf("new window did not replace exhausted window: got %+v, want %+v", got, want)
	}

	// A request sent before the reset can finish after the first new-window request.
	observeRateLimit(ctx, observationHeaders("core", "1", current.Unix()))
	if got := ObservedRateLimits(ctx)["core"]; got != want {
		t.Fatalf("delayed response replaced newer window: got %+v, want %+v", got, want)
	}
}
