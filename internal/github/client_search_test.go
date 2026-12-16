package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

func searchRateHeaders(w http.ResponseWriter, limit, remaining int) {
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
}

func TestSearchRateAccountingDoesNotChangeCore(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search/commits" {
			searchRateHeaders(w, 30, 29)
		} else {
			searchRateHeaders(w, 5000, 3999)
		}
		fmt.Fprint(w, `{}`)
	})
	c := p.client
	c.backends[0].REST.RateLimit = RateLimit{Limit: 5000, Remaining: 4000}
	var body any
	if err := c.Get(context.Background(), "search/commits?q=hash:abc", &body); err != nil {
		t.Fatal(err)
	}
	if got := c.GetRateLimit(); got.Limit != 5000 || got.Remaining != 4000 || c.Headroom() != 0.8 {
		t.Fatalf("search overwrote core: %+v", got)
	}
	if err := c.Get(context.Background(), "repos/up/root", &body); err != nil {
		t.Fatal(err)
	}
	if c.backends[0].SearchBudget.RateLimit.Remaining != 29 || c.GetRateLimit().Remaining != 3999 {
		t.Fatalf("resources not independent: search=%+v core=%+v", c.backends[0].SearchBudget.RateLimit, c.GetRateLimit())
	}
}

func TestSearchReserveBeforeDispatchAndRetry(t *testing.T) {
	for _, tc := range []struct {
		name      string
		remaining int
		status    int
		reserve   float64
		wantCalls int
		wantError bool
	}{
		{"before_dispatch", 1, http.StatusOK, 0.1, 0, true},
		{"before_retry", 2, http.StatusBadGateway, 0.1, 1, true},
		{"explicit_zero", 1, http.StatusOK, 0, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				searchRateHeaders(w, 10, tc.remaining-1)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{}`)
			})
			p.client.backends[0].SearchBudget.RateLimit = RateLimit{Limit: 10, Remaining: tc.remaining, Reset: time.Now().Add(time.Minute)}
			var body any
			err := p.client.Get(withRequestReserve(context.Background(), tc.reserve), "search/commits", &body)
			if calls != tc.wantCalls || errors.Is(err, forge.ErrRateReserve) != tc.wantError || !tc.wantError && err != nil {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestSearchCooldownDoesNotDisableCoreBackend(t *testing.T) {
	coreCalls := 0
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search/commits" {
			searchRateHeaders(w, 30, 20)
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
		} else {
			coreCalls++
		}
		fmt.Fprint(w, `{}`)
	})
	var body any
	err := p.client.Get(context.Background(), "search/commits", &body)
	var rateError *RateLimitError
	if !errors.As(err, &rateError) {
		t.Fatalf("expected search limit, got %v", err)
	}
	if err := p.client.Get(context.Background(), "repos/up/root", &body); err != nil || coreCalls != 1 {
		t.Fatalf("core disabled by search limit: calls=%d err=%v", coreCalls, err)
	}
}

func TestSearchDispatchSkipsReservedIdentityAndRefreshesReset(t *testing.T) {
	requests := 0
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { requests++; fmt.Fprint(w, `{}`) })
	c := p.client
	first := c.backends[0]
	first.SearchBudget.RateLimit = RateLimit{Limit: 30, Remaining: 3, Reset: time.Now().Add(time.Minute)}
	second := &backend{Rest: first.Rest, REST: newBudget(), SearchBudget: budgetState{RateLimit: RateLimit{Limit: 30, Remaining: 3, Reset: time.Now().Add(-time.Minute)}, Limiter: newLimiterRPM(1e9, 10)}}
	c.installBackends([]*backend{first, second})
	var body any
	if err := c.Get(withRequestReserve(context.Background(), 0.1), "search/commits", &body); err != nil {
		t.Fatal(err)
	}
	if requests != 1 || first.SearchBudget.RateLimit.Remaining != 3 || second.SearchBudget.RateLimit.Remaining != 29 {
		t.Fatalf("requests=%d first=%+v second=%+v", requests, first.SearchBudget.RateLimit, second.SearchBudget.RateLimit)
	}
}

func TestSearchResourcePaths(t *testing.T) {
	for _, path := range []string{"search/commits?q=hash:abc", "/search/repositories?q=test", "https://api.github.com/search/commits?page=2", "https://github.example/api/v3/search/repositories"} {
		if restResource(path) != resourceSearch {
			t.Errorf("not search: %s", path)
		}
	}
	if restResource("repos/search/contents/search/file") != resourceREST {
		t.Fatal("ordinary repository path treated as search")
	}
}

func TestSearchReserveClaimsAreAtomic(t *testing.T) {
	var requests atomic.Int32
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); fmt.Fprint(w, `{}`) })
	p.client.backends[0].SearchBudget.RateLimit = RateLimit{Limit: 10, Remaining: 5, Reset: time.Now().Add(time.Minute)}
	start := make(chan struct{})
	done := make(chan error, 12)
	for range 12 {
		go func() {
			<-start
			var body any
			done <- p.client.Get(withRequestReserve(context.Background(), 0.1), "search/commits", &body)
		}()
	}
	close(start)
	succeeded := 0
	for range 12 {
		if err := <-done; err == nil {
			succeeded++
		} else if !errors.Is(err, forge.ErrRateReserve) {
			t.Fatalf("unexpected failure: %v", err)
		}
	}
	if succeeded != 4 || requests.Load() != 4 || p.client.backends[0].SearchBudget.RateLimit.Remaining != 1 {
		t.Fatalf("succeeded=%d requests=%d remaining=%d", succeeded, requests.Load(), p.client.backends[0].SearchBudget.RateLimit.Remaining)
	}
}

func TestSearchReserveRecheckedAfterPacingWait(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request crossed reserve after waiting: %s", r.URL)
	})
	c := p.client
	b := c.backends[0]
	b.SearchBudget.RateLimit = RateLimit{Limit: 10, Remaining: 2, Reset: time.Now().Add(time.Minute)}
	lim := newLimiterRPM(60, 1)
	clock := time.Now()
	lim.tokens, lim.last = 0, clock
	lim.now = func() time.Time { return clock }
	lim.sleep = func(_ context.Context, d time.Duration) error {
		clock = clock.Add(d)
		c.pool.mu.Lock()
		b.SearchBudget.RateLimit.Remaining = 1
		c.pool.mu.Unlock()
		return nil
	}
	b.SearchBudget.Limiter = lim
	var body any
	if err := c.Get(withRequestReserve(context.Background(), 0.1), "search/commits", &body); !errors.Is(err, forge.ErrRateReserve) {
		t.Fatalf("expected reserve failure after waiting, got %v", err)
	}
}

func TestCoreReserveStopsAnotherPacingSleep(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request at reserve: %s", r.URL) })
	c := p.client
	b := c.backends[0]
	b.REST.RateLimit = RateLimit{Limit: 60, Remaining: 7, Reset: time.Now().Add(time.Hour)}
	lim := newLimiterRPM(3, 1)
	lim.tokens = 0
	lim.now = func() time.Time { return lim.last }
	lim.sleep = func(context.Context, time.Duration) error {
		if b.REST.RateLimit.Remaining == 6 {
			t.Fatal("asked to sleep again at the reserve")
		}
		// Another worker claimed the last point and consumed the available pacing token.
		b.REST.RateLimit.Remaining = 6
		return nil
	}
	b.REST.Limiter = lim
	var body any
	if err := c.Get(withRequestReserve(t.Context(), 0.1), "repos/up/project/readme", &body); !errors.Is(err, forge.ErrRateReserve) {
		t.Fatalf("got %v, want reserve", err)
	}
}

func TestRelatedCoreReserveIncludesRetries(t *testing.T) {
	for _, remaining := range []int{6, 7} {
		var calls atomic.Int32
		p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		})
		p.client.backends[0].REST.RateLimit = RateLimit{Limit: 60, Remaining: remaining, Reset: time.Now().Add(time.Minute)}
		report := p.emitRelated(t.Context(), "up", "root", nil, nil, make(chan forge.ForkMsg, 1))
		if int(calls.Load()) != remaining-6 || report.RelatedDiscovery.Reasons[0] != "rate_reserve" {
			t.Fatalf("remaining=%d calls=%d report=%+v", remaining, calls.Load(), report.RelatedDiscovery)
		}
	}
}

func TestCoreResponsesCannotRestoreClaims(t *testing.T) {
	reset := time.Unix(time.Now().Add(time.Hour).Unix(), 0)
	c := &Client{}
	c.ensurePool()
	b := c.backends[0]
	b.REST.RateLimit = RateLimit{Limit: 60, Remaining: 8, Used: 52, Reset: reset}
	// Leave both requests in flight when the first response arrives.
	for range 2 {
		if _, err := c.requestBudget(b, resourceREST, 0.1, true); err != nil {
			t.Fatal(err)
		}
	}
	reply := func(at time.Time, remaining int) {
		h := http.Header{}
		h.Set("X-RateLimit-Remaining", fmt.Sprint(remaining))
		h.Set("X-RateLimit-Used", fmt.Sprint(60-remaining))
		h.Set("X-RateLimit-Reset", fmt.Sprint(at.Unix()))
		c.updateRateLimitFor(b, &http.Response{Header: h})
	}
	reply(reset, 7)
	if _, err := c.requestBudget(b, resourceREST, 0.1, true); !errors.Is(err, forge.ErrRateReserve) {
		t.Fatalf("third claim: %v", err)
	}
	rl := &b.REST.RateLimit
	if rl.Remaining != 6 || rl.Used != 54 {
		t.Fatalf("out-of-order response restored a claim: %+v", rl)
	}
	reply(reset.Add(time.Hour), 59)
	if rl.Remaining != 59 || rl.Used != 1 {
		t.Fatalf("new window did not replenish: %+v", rl)
	}
}
