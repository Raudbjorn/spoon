package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestParseRelatedRepos(t *testing.T) {
	got, err := ParseRelatedRepos([]string{"Owner/Repo", "owner/repo", "other/re.po"})
	if err != nil || !reflect.DeepEqual(got, []string{"owner/repo", "other/re.po"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", "a/..", "a/.", "https://github.com/a/b", "a/b/c", "--upload-pack=x/repo", "a/b\n", "a/b?x=y"} {
		if _, err := ParseRelatedRepos([]string{bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = fmt.Sprintf("o/r%d", i)
	}
	if _, err := ParseRelatedRepos(many); err == nil {
		t.Fatal("accepted 21 candidates")
	}
	for _, repo := range []string{"", "topic:go", "https://gitlab.com/a/b"} {
		if err := ValidateRelatedTarget(repo, "", ""); err == nil {
			t.Errorf("accepted upstream %q", repo)
		}
	}
	if err := ValidateRelatedTarget("a/b", "github", ""); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRelatedTarget("a/b", "github", "github.example.com"); err == nil {
		t.Fatal("accepted enterprise")
	}
}

func TestRelatedListingPreservesNativeCoverage(t *testing.T) {
	for _, bounded := range []bool{false, true} {
		t.Run(fmt.Sprint(bounded), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/graphql":
					fmt.Fprint(w, `{"data":{"r0":{"forkCount":1,"forks":{"totalCount":1,"nodes":[{"databaseId":1,"nameWithOwner":"native/fork","name":"fork","owner":{"login":"native"},"forkCount":0}]}},"rateLimit":{"limit":5000,"remaining":4999,"cost":1}}}`)
				case "/repos/up/root/forks":
					fmt.Fprint(w, `[{"id":1,"full_name":"native/fork","name":"fork","owner":{"login":"native"}}]`)
				case "/repos/up/root":
					fmt.Fprint(w, `{"id":100,"full_name":"up/root","private":false,"default_branch":"main"}`)
				case "/repos/other/renamed":
					fmt.Fprint(w, `{"id":2,"full_name":"other/renamed","private":false,"fork":false,"default_branch":"main","created_at":"2026-11-01T00:00:00Z","pushed_at":"2024-01-01T00:00:00Z"}`)
				case "/repos/other/secret":
					fmt.Fprint(w, `{"id":3,"full_name":"other/secret","private":true,"default_branch":"main"}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			client := newTestClient(t, srv)
			if bounded {
				client = newTestClientGQL(t, srv)
			}
			p := NewGHProvider(client, AuthStatus{})
			if err := p.ConfigureRelatedRepos([]string{"native/fork", "other/renamed", "other/secret"}); err != nil {
				t.Fatal(err)
			}
			p.SetCompareBaseline("up", "root", "main", "")
			calls := 0
			p.relatedInspect = func(ctx context.Context, r relatedGitRequest) relatedGitResult {
				// Related admission is part of the same bounded acquisition as native forks.
				if deadline, ok := ctx.Deadline(); bounded && (!ok || time.Until(deadline) > time.Second) {
					t.Error("related verification escaped the network elapsed limit")
				}
				calls++
				if r.Compare || r.Candidate != "other/renamed" || r.Upstream != "up/root" {
					t.Fatalf("bad request: %+v", r)
				}
				return relatedGitResult{Status: "verified", Elapsed: time.Second, Evidence: &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: r.Upstream, CandidateRepo: r.Candidate, UpstreamBranch: "main", CandidateBranch: "side", UpstreamHeadSHA: "u", CandidateHeadSHA: "c", CommonAncestorSHA: "base"}}
			}
			var ch <-chan forge.ForkMsg
			var err error
			if bounded {
				ch, err = p.ListForksBounded(context.Background(), "up", "root", forge.BoundedOptions{MaxDepth: 2, MaxNodes: 10, MaxPages: 10, MaxElapsed: time.Second})
			} else {
				ch, err = p.ListForks(context.Background(), "up", "root")
			}
			if err != nil {
				t.Fatal(err)
			}
			var rows []forge.T1Data
			var report *forge.AcquisitionReport
			for msg := range ch {
				if msg.Err != nil {
					t.Fatal(msg.Err)
				}
				if msg.Report != nil {
					report = msg.Report
				} else {
					rows = append(rows, msg.Fork)
				}
			}
			if len(rows) != 2 || calls != 1 {
				t.Fatalf("rows=%+v calls=%d", rows, calls)
			}
			related := rows[1]
			if !related.IsRelated() || related.ParentFullPath != "" || related.SourceFullPath != "" || related.DepthFromRoot != 0 {
				t.Fatalf("fabricated lineage: %+v", related)
			}
			if !related.CreatedAt.After(related.PushedAt) {
				t.Fatal("import dates changed")
			}
			if report == nil || report.UniqueRows != 1 || len(report.Related) != 3 {
				t.Fatalf("report=%+v", report)
			}
			statuses := []string{}
			for _, o := range report.Related {
				statuses = append(statuses, o.Status)
			}
			if !reflect.DeepEqual(statuses, []string{"duplicate", "verified", "unsupported"}) {
				t.Fatalf("outcomes=%v", statuses)
			}
		})
	}
}

func TestRelatedCompareRequiresFreshProofAndSharesBudget(t *testing.T) {
	p := NewGHProvider(nil, AuthStatus{})
	if err := p.ConfigureRelatedRepos([]string{"other/repo"}); err != nil {
		t.Fatal(err)
	}
	p.SetCompareBaseline("up", "root", "main", "")
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/root", CandidateRepo: "other/repo", CommonAncestorSHA: "base"}
	f := forge.T1Data{ID: "other/repo", DefaultBranch: "main", Relationship: proof}
	got, err := p.Compare(context.Background(), f, "main")
	if err != nil || got.Performed || !strings.Contains(got.UnavailableReason, "current-run") {
		t.Fatalf("stale accepted: %+v %v", got, err)
	}
	p.relatedEvidence[f.ID] = proof
	p.relatedRemaining[f.ID] = time.Second
	p.relatedInspect = func(_ context.Context, r relatedGitRequest) relatedGitResult {
		if !r.Compare || r.Expected != proof || r.Budget != time.Second {
			t.Fatalf("request=%+v", r)
		}
		return relatedGitResult{Status: "verified", Evidence: proof, Elapsed: time.Second, T2: &forge.T2Data{UnavailableReason: "incomplete ancestry"}}
	}
	got, err = p.Compare(context.Background(), f, "main")
	if err != nil || got.Performed || got.UnavailableReason != "incomplete ancestry" {
		t.Fatalf("got %+v %v", got, err)
	}
	p.relatedInspect = func(context.Context, relatedGitRequest) relatedGitResult {
		t.Fatal("exhausted budget invoked engine")
		return relatedGitResult{}
	}
	got, _ = p.Compare(context.Background(), f, "main")
	if !strings.Contains(got.UnavailableReason, "budget") {
		t.Fatalf("got %+v", got)
	}
}

func TestRelatedRowsBypassNetworkBatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("related row reached network: %s", r.URL)
		w.WriteHeader(500)
	}))
	defer srv.Close()
	p := NewGHProvider(newTestClientGQL(t, srv), AuthStatus{})
	f := []forge.T1Data{{ID: "o/r", Owner: "o", Name: "r", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}}
	if _, _, err := p.BatchCompare(context.Background(), f, nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := p.DivergentBranchCounts(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.MergeCommitHistory(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MissingRepos(context.Background(), f); err != nil {
		t.Fatal(err)
	}
}

func TestRelatedMetadataOutcomes(t *testing.T) {
	for _, body := range []string{`{"id":3,"full_name":"other/r","private":false,"fork":true,"default_branch":"main"}`, `{"id":3,"full_name":"other/r","default_branch":"main"}`, `{"id":0,"private":false}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/up/root" {
				fmt.Fprint(w, `{"private":false}`)
			} else {
				fmt.Fprint(w, body)
			}
		}))
		p := NewGHProvider(newTestClient(t, srv), AuthStatus{})
		_ = p.ConfigureRelatedRepos([]string{"other/r"})
		p.relatedInspect = func(context.Context, relatedGitRequest) relatedGitResult {
			t.Fatal("unsupported metadata reached Git")
			return relatedGitResult{}
		}
		out := make(chan forge.ForkMsg, 1)
		report := p.emitRelated(context.Background(), "up", "root", nil, nil, out)
		if len(out) != 0 || report == nil || len(report.Related) != 1 || report.Related[0].Status == "verified" {
			raw, _ := json.Marshal(report)
			t.Fatalf("report=%s", raw)
		}
		srv.Close()
	}
}

func TestRelatedOutcomeUsesCanonicalCandidateForInvalidation(t *testing.T) {
	checkedAt := time.Now().UTC()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/up/root" {
			fmt.Fprint(w, `{"private":false,"default_branch":"main"}`)
		} else {
			fmt.Fprint(w, `{"id":3,"full_name":"new/name","private":false,"fork":false,"default_branch":"main"}`)
		}
	}))
	defer srv.Close()
	p := NewGHProvider(newTestClient(t, srv), AuthStatus{})
	if err := p.ConfigureRelatedRepos([]string{"old/name"}); err != nil {
		t.Fatal(err)
	}
	p.relatedInspect = func(_ context.Context, req relatedGitRequest) relatedGitResult {
		if req.Candidate != "new/name" {
			t.Fatalf("candidate=%q", req.Candidate)
		}
		return relatedGitResult{Status: "unrelated", ObservedAt: checkedAt}
	}
	report := p.emitRelated(context.Background(), "up", "root", nil, nil, make(chan forge.ForkMsg, 1))
	if report == nil || len(report.Related) != 1 || report.Related[0].Repository != "new/name" || report.Related[0].Status != "unrelated" || !report.Related[0].ObservedAt.Equal(checkedAt) {
		t.Fatalf("noncanonical invalidation outcome: %+v", report)
	}
}

func TestRelatedComparePreservesInvalidationObservationTime(t *testing.T) {
	for _, withT2 := range []bool{false, true} {
		t.Run(fmt.Sprint(withT2), func(t *testing.T) {
			p := NewGHProvider(nil, AuthStatus{})
			if err := p.ConfigureRelatedRepos([]string{"other/repo"}); err != nil {
				t.Fatal(err)
			}
			p.SetCompareBaseline("up", "root", "main", "")
			initial := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
			checked := initial.Add(time.Minute)
			proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/root", CandidateRepo: "other/repo", ObservedAt: initial, VerifiedAt: initial.Add(time.Second)}
			p.relatedEvidence["other/repo"] = proof
			p.relatedInspect = func(context.Context, relatedGitRequest) relatedGitResult {
				result := relatedGitResult{Invalidated: true, ObservedAt: checked, Reason: "witness_heads_changed"}
				if withT2 {
					result.T2 = &forge.T2Data{UnavailableReason: result.Reason}
				}
				return result
			}
			got, err := p.Compare(context.Background(), forge.T1Data{ID: "other/repo", Relationship: proof}, "main")
			if err != nil || !got.RelationshipInvalidated || !got.RelationshipCheckedAt.Equal(checked) || !proof.ObservedAt.Equal(initial) {
				t.Fatalf("observation ordering lost: %+v %v", got, err)
			}
		})
	}
}

func TestRelatedShutdownCancelsAndJoinsGit(t *testing.T) {
	p := NewGHProvider(nil, AuthStatus{})
	if err := p.ConfigureRelatedRepos([]string{"other/copy"}); err != nil {
		t.Fatal(err)
	}
	started, cleaned := make(chan struct{}), make(chan struct{})
	p.relatedInspect = func(ctx context.Context, req relatedGitRequest) relatedGitResult {
		close(started)
		<-ctx.Done()
		close(cleaned)
		return relatedGitResult{}
	}
	go p.inspectRelatedRepo(t.Context(), relatedGitRequest{Candidate: "other/copy"})
	<-started
	done := make(chan struct{})
	go func() { p.CloseRelatedGit(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Git work wasn't cancelled")
	}
	select {
	case <-cleaned:
	default:
		t.Fatal("shutdown returned before cleanup")
	}
	if result := p.inspectRelatedRepo(t.Context(), relatedGitRequest{}); result.Status != "unverified" {
		t.Fatal("new work accepted after shutdown")
	}
}
