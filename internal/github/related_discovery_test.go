package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

func discoveryTestProvider(t *testing.T, handler http.HandlerFunc) *GHProvider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv)
	c.ensurePool()
	c.global = newLimiterRPM(1e9, 1000)
	c.backends[0].SearchBudget.Limiter = newLimiterRPM(1e9, 1000)
	c.sleepFn = func(context.Context, time.Duration) error { return nil }
	p := NewGHProvider(c, AuthStatus{})
	if err := p.ConfigureRelatedDiscovery(true); err != nil {
		t.Fatal(err)
	}
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		return relatedSeedResult{SHAs: []string{strings.Repeat("a", 40)}}
	}
	return p
}

func discoveryTestRoot() relatedMetadata {
	public := false
	return relatedMetadata{ForkInfo: ForkInfo{ID: 100, FullName: "up/root", DefaultBranch: "main"}, Private: &public}
}

func discoverySearchItem(sha, name string, id int64, fork, private any) map[string]any {
	return map[string]any{"sha": sha, "repository": map[string]any{"id": id, "full_name": name, "private": private, "fork": fork}}
}

func writeDiscoverySearch(w http.ResponseWriter, total int, incomplete bool, items []map[string]any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"total_count": total, "incomplete_results": incomplete, "items": items})
}

func TestRelatedDiscoveryFiltersAndDeduplicates(t *testing.T) {
	queries := 0
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		queries++
		sha := strings.Repeat(string(rune('a'+queries-1)), 40)
		if r.URL.Path != "/search/commits" || r.URL.Query().Get("q") != "hash:"+sha+" is:public" || r.URL.Query().Get("per_page") != "100" {
			t.Errorf("unexpected search: %s", r.URL.String())
		}
		items := []map[string]any{
			discoverySearchItem(sha, "up/root", 100, false, false),
			discoverySearchItem(sha, "native/renamed", 1, false, false),
			discoverySearchItem(sha, "manual/repo", 2, false, false),
			discoverySearchItem(sha, "fork/repo", 3, true, false),
			discoverySearchItem(sha, "private/repo", 4, false, true),
			discoverySearchItem(sha, "missing/fork", 5, nil, false),
			discoverySearchItem(sha, "missing/privacy", 6, false, nil),
			discoverySearchItem(sha, "missing/id", 0, false, false),
			discoverySearchItem(sha, "invalid/..", 7, false, false),
			discoverySearchItem(strings.Repeat("f", 40), "wrong/hash", 8, false, false),
			discoverySearchItem(sha, "Zed/Repo", 9, false, false),
			discoverySearchItem(sha, "alpha/repo", 10, false, false),
			discoverySearchItem(sha, "zed/renamed", 9, false, false),
		}
		writeDiscoverySearch(w, len(items), false, items)
	})
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		return relatedSeedResult{SHAs: []string{strings.Repeat("a", 40), strings.Repeat("a", 40), strings.Repeat("b", 40)}}
	}
	names, report := p.discoverRelated(context.Background(), "up/root", discoveryTestRoot(), nil, []string{"manual/repo"}, map[string]bool{"up/root": true}, map[int64]bool{1: true})
	if !reflect.DeepEqual(names, []string{"alpha/repo", "zed/renamed"}) || queries != 2 {
		t.Fatalf("names=%v queries=%d", names, queries)
	}
	if report.Candidates != 2 || report.RawMatches != 26 || report.Queries != 2 || report.Pages != 2 || report.Status != "partial" {
		t.Fatalf("report=%+v", report)
	}
}

func TestRelatedDiscoveryBoundedPagesAndQueries(t *testing.T) {
	calls := 0
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 || page > 2 {
			t.Errorf("page=%d", page)
		}
		sha := strings.TrimSuffix(strings.TrimPrefix(r.URL.Query().Get("q"), "hash:"), " is:public")
		items := make([]map[string]any, 100)
		for i := range items {
			items[i] = discoverySearchItem(sha, "up/root", 100, false, false)
		}
		writeDiscoverySearch(w, 1000, false, items)
	})
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		return relatedSeedResult{SHAs: []string{strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40), strings.Repeat("e", 40)}}
	}
	names, report := p.discoverRelated(context.Background(), "up/root", discoveryTestRoot(), nil, nil, map[string]bool{"up/root": true}, nil)
	if len(names) != 0 || calls != 8 || report.Pages != 8 || report.Queries != 4 || report.RawMatches != 800 || !report.Truncated || !slices.Contains(report.Reasons, "page_limit") || !slices.Contains(report.Reasons, "query_limit") {
		t.Fatalf("names=%v calls=%d report=%+v", names, calls, report)
	}
}

func TestRelatedDiscoveryCandidateCapAndIncompleteHistory(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		for i := 0; i < 21; i++ {
			items = append(items, discoverySearchItem(strings.Repeat("a", 40), fmt.Sprintf("o/r%02d", i), int64(i+1), false, false))
		}
		writeDiscoverySearch(w, 21, true, items)
	})
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		return relatedSeedResult{SHAs: []string{strings.Repeat("a", 40)}, Incomplete: true, Reason: "history_limit"}
	}
	names, report := p.discoverRelated(context.Background(), "up/root", discoveryTestRoot(), nil, nil, nil, nil)
	if len(names) != 20 || names[0] != "o/r00" || names[19] != "o/r19" || !report.Truncated || !report.Incomplete || report.RawMatches != 21 || !slices.Contains(report.Reasons, "candidate_limit") || !slices.Contains(report.Reasons, "search_index_incomplete") || !slices.Contains(report.Reasons, "history_limit") {
		t.Fatalf("names=%v report=%+v", names, report)
	}
}

func TestRelatedDiscoveryPreservesCandidatesOnSearchFailure(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			w.Header().Set("Link", `<https://untrusted.invalid/steal>; rel="next"`)
			writeDiscoverySearch(w, 1, false, []map[string]any{discoverySearchItem(strings.Repeat("a", 40), "found/repo", 1, false, false)})
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"message":"search unavailable"}`)
	})
	names, report := p.discoverRelated(context.Background(), "up/root", discoveryTestRoot(), nil, nil, nil, nil)
	if !reflect.DeepEqual(names, []string{"found/repo"}) || report.Pages != 2 || !slices.Contains(report.Reasons, "search_unavailable") || report.Status != "partial" {
		t.Fatalf("names=%v report=%+v", names, report)
	}
}

func TestRelatedDiscoveryEligibilityAndCancellation(t *testing.T) {
	for _, mode := range []string{"private", "unknown", "missing_branch", "canceled", "core_reserve", "search_reserve"} {
		t.Run(mode, func(t *testing.T) {
			p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %s", r.URL) })
			root := discoveryTestRoot()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "private":
				private := true
				root.Private = &private
			case "unknown":
				root.Private = nil
			case "missing_branch":
				root.DefaultBranch = ""
			case "canceled":
				cancel()
			case "core_reserve":
				p.client.backends[0].REST.RateLimit = RateLimit{Limit: 5000, Remaining: 100}
			case "search_reserve":
				p.client.backends[0].SearchBudget.RateLimit = RateLimit{Limit: 30, Remaining: 3, Reset: time.Now().Add(time.Minute)}
			}
			names, report := p.discoverRelated(ctx, "up/root", root, nil, nil, nil, nil)
			if len(names) != 0 || report.Status == "searched" {
				t.Fatalf("names=%v report=%+v", names, report)
			}
		})
	}
}

func TestRelatedDiscoveryManualUnionAndCanonicalUpstream(t *testing.T) {
	var inspected []string
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/old/root":
			fmt.Fprint(w, `{"id":100,"full_name":"new/root","private":false,"default_branch":"main"}`)
		case "/search/commits":
			sha := strings.Repeat("a", 40)
			writeDiscoverySearch(w, 3, false, []map[string]any{discoverySearchItem(sha, "automatic/repo", 2, false, false), discoverySearchItem(sha, "manual/repo", 1, false, false), discoverySearchItem(sha, "new/root", 100, false, false)})
		case "/repos/manual/repo", "/repos/automatic/repo":
			name := strings.TrimPrefix(r.URL.Path, "/repos/")
			id := 1
			if name == "automatic/repo" {
				id = 2
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": name, "private": false, "fork": false, "default_branch": "main"})
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	if err := p.ConfigureRelatedRepos([]string{"manual/repo"}); err != nil {
		t.Fatal(err)
	}
	p.SetCompareBaseline("old", "root", "main", "")
	p.relatedSeeds = func(_ context.Context, req relatedGitRequest) relatedSeedResult {
		if req.Upstream != "new/root" {
			t.Errorf("seed upstream=%s", req.Upstream)
		}
		return relatedSeedResult{SHAs: []string{strings.Repeat("a", 40)}}
	}
	p.relatedInspect = func(ctx context.Context, req relatedGitRequest) relatedGitResult {
		inspected = append(inspected, req.Candidate)
		if req.Upstream != "new/root" || req.Baseline != "new/root" {
			t.Errorf("noncanonical Git request %+v", req)
		}
		if req.Candidate == "automatic/repo" {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > relatedDiscoveryVerificationBudget {
				t.Error("automatic verification missing aggregate deadline")
			}
		} else if _, ok := ctx.Deadline(); ok {
			t.Error("manual candidate inherited automatic deadline")
		}
		return relatedGitResult{Status: "verified", Evidence: &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: req.Upstream, CandidateRepo: req.Candidate}}
	}
	out := make(chan forge.ForkMsg, 3)
	report := p.emitRelated(context.Background(), "old", "root", nil, &forge.AcquisitionReport{UniqueRows: 7}, out)
	if len(out) != 2 || !reflect.DeepEqual(inspected, []string{"manual/repo", "automatic/repo"}) || report.UniqueRows != 7 || report.RelatedDiscovery.Candidates != 1 || len(report.Related) != 2 || !p.ExplicitRelatedReposEnabled() {
		t.Fatalf("inspected=%v rows=%d report=%+v", inspected, len(out), report)
	}
}

func TestRelatedDiscoveryDisabledByDefault(t *testing.T) {
	p := NewGHProvider(nil, AuthStatus{})
	if p.RelatedDiscoveryEnabled() || p.RelatedReposEnabled() || p.ExplicitRelatedReposEnabled() {
		t.Fatal("provider enables acquisition without caller configuration")
	}
	if err := p.ConfigureRelatedDiscovery(true); err != nil || !p.RelatedReposEnabled() || p.ExplicitRelatedReposEnabled() {
		t.Fatalf("discovery state invalid: %v", err)
	}
	enterprise := NewGHProvider(nil, AuthStatus{Host: "github.example.com"})
	if err := enterprise.ConfigureRelatedDiscovery(true); err == nil {
		t.Fatal("enterprise discovery accepted")
	}
}

func TestRelatedDiscoveryCancellationWhileWaitingForGit(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %s", r.URL) })
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		t.Fatal("seed work started while previous Git work held the gate")
		return relatedSeedResult{}
	}
	p.relatedGate <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *forge.RelatedDiscoveryReport, 1)
	go func() {
		_, report := p.discoverRelated(ctx, "up/root", discoveryTestRoot(), nil, nil, nil, nil)
		done <- report
	}()
	cancel()
	select {
	case report := <-done:
		if report.Status != "partial" || report.Pages != 0 {
			t.Fatalf("report=%+v", report)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not unblock Git gate")
	}
	<-p.relatedGate
}

func TestRelatedDiscoveryCancellationSkipsRemainingVerification(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/up/root":
			fmt.Fprint(w, `{"id":100,"full_name":"up/root","private":false,"default_branch":"main"}`)
		case "/search/commits":
			sha := strings.Repeat("a", 40)
			writeDiscoverySearch(w, 2, false, []map[string]any{discoverySearchItem(sha, "first/repo", 1, false, false), discoverySearchItem(sha, "second/repo", 2, false, false)})
		case "/repos/first/repo":
			fmt.Fprint(w, `{"id":1,"full_name":"first/repo","private":false,"fork":false,"default_branch":"main"}`)
		default:
			t.Errorf("request after cancellation: %s", r.URL)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	p.relatedInspect = func(context.Context, relatedGitRequest) relatedGitResult {
		calls++
		cancel()
		return relatedGitResult{Status: "unverified", Reason: "canceled"}
	}
	report := p.emitRelated(ctx, "up", "root", nil, nil, make(chan forge.ForkMsg, 2))
	if calls != 1 || report.RelatedDiscovery.VerificationSkipped != 1 || report.RelatedDiscovery.Status != "partial" || len(report.Related) != 2 || report.Related[1].Status != "unverified" {
		t.Fatalf("calls=%d report=%+v discovery=%+v", calls, report, report.RelatedDiscovery)
	}
}

func TestRelatedDiscoverySharesGitBudgetWithT2AndCanonicalIdentity(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/up/root":
			fmt.Fprint(w, `{"id":100,"full_name":"up/root","private":false,"default_branch":"main"}`)
		case "/search/commits":
			writeDiscoverySearch(w, 1, false, []map[string]any{discoverySearchItem(strings.Repeat("a", 40), "old/repo", 1, false, false)})
		case "/repos/old/repo":
			fmt.Fprint(w, `{"id":1,"full_name":"renamed/repo","private":false,"fork":false,"default_branch":"main"}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	p.SetCompareBaseline("up", "root", "main", "")
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/root", CandidateRepo: "renamed/repo"}
	calls := 0
	p.relatedInspect = func(_ context.Context, req relatedGitRequest) relatedGitResult {
		calls++
		switch calls {
		case 1:
			if req.Candidate != "renamed/repo" || req.Compare || req.Budget != time.Minute {
				t.Fatalf("admission request=%+v", req)
			}
			return relatedGitResult{Status: "verified", Evidence: proof, Elapsed: 45 * time.Second}
		case 2:
			if !req.Compare || req.Budget != 15*time.Second {
				t.Fatalf("T2 did not inherit aggregate budget: %+v", req)
			}
			return relatedGitResult{Status: "verified", Evidence: proof, T2: &forge.T2Data{Performed: true}, Elapsed: 15 * time.Second}
		case 3:
			if req.Candidate != "manual/repo" || req.Budget != relatedWorkBudget {
				t.Fatalf("manual budget changed: %+v", req)
			}
			return relatedGitResult{Status: "unverified", Reason: "fixture manual"}
		default:
			t.Fatal("Git work after aggregate exhaustion")
		}
		return relatedGitResult{}
	}
	out := make(chan forge.ForkMsg, 1)
	report := p.emitRelated(context.Background(), "up", "root", nil, nil, out)
	if len(out) != 1 || report.Related[0].Repository != "renamed/repo" {
		t.Fatalf("report=%+v rows=%d", report, len(out))
	}
	fork := (<-out).Fork
	if got, err := p.Compare(context.Background(), fork, "main"); err != nil || !got.Performed {
		t.Fatalf("T2=%+v err=%v", got, err)
	}
	if got, err := p.Compare(context.Background(), fork, "main"); err != nil || got.Performed || !strings.Contains(got.UnavailableReason, "budget exhausted") || calls != 2 {
		t.Fatalf("exhausted T2=%+v err=%v calls=%d", got, err, calls)
	}
	p.inspectRelatedRepo(context.Background(), relatedGitRequest{Candidate: "manual/repo"})
	if calls != 3 {
		t.Fatalf("manual work skipped after automatic exhaustion: calls=%d", calls)
	}
}

func TestRelatedDiscoveryReportsRootMetadataReserve(t *testing.T) {
	p := discoveryTestProvider(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("request crossed core reserve: %s", r.URL) })
	p.client.backends[0].REST.RateLimit = RateLimit{Limit: 5000, Remaining: 100}
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		t.Fatal("Git seed work despite reserve")
		return relatedSeedResult{}
	}
	report := p.emitRelated(context.Background(), "up", "root", nil, nil, make(chan forge.ForkMsg, 1))
	discovery := report.RelatedDiscovery
	if discovery.Status != "unavailable" || !reflect.DeepEqual(discovery.Reasons, []string{"rate_reserve"}) || discovery.Queries != 0 || discovery.Pages != 0 || len(report.Related) != 0 {
		t.Fatalf("discovery=%+v outcomes=%v", discovery, report.Related)
	}
}

func TestRelatedSeedPanicReleasesGitGate(t *testing.T) {
	p := NewGHProvider(nil, AuthStatus{})
	p.relatedSeeds = func(context.Context, relatedGitRequest) relatedSeedResult {
		panic("seed failed")
	}
	root := relatedMetadata{Private: new(bool)}
	root.DefaultBranch = "main"
	func() {
		defer func() {
			if recover() != "seed failed" {
				t.Fatal("did not reach the seed helper")
			}
		}()
		p.discoverRelated(t.Context(), "up/root", root, nil, nil, nil, nil)
	}()
	if len(p.relatedGate) != 0 || p.relatedCancel != nil {
		t.Fatal("seed failure left the Git gate held")
	}
}
