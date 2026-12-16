package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestRelatedDiscoveryVerifiesSearchHintsWithoutManualCandidates(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	root := relatedFixtureGit(t, upstream, "rev-parse", "HEAD")
	candidate := relatedFixtureClone(t, upstream)
	unrelated := relatedFixtureRepo(t)
	relatedFixtureCommit(t, upstream, "upstream.go", "package upstream\n", "upstream work")
	relatedFixtureCommit(t, candidate, "feature.go", "package feature\n", "candidate work")
	opts := relatedGitOptions{urls: map[string]string{
		"owner/upstream":  "file://" + upstream,
		"owner/candidate": "file://" + candidate,
		"owner/unrelated": "file://" + unrelated,
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/upstream/forks":
			fmt.Fprint(w, `[]`)
		case "/repos/owner/upstream":
			fmt.Fprint(w, `{"id":1,"full_name":"owner/upstream","private":false,"fork":false,"default_branch":"main"}`)
		case "/repos/owner/candidate":
			fmt.Fprint(w, `{"id":2,"full_name":"owner/candidate","private":false,"fork":false,"default_branch":"main"}`)
		case "/repos/owner/unrelated":
			fmt.Fprint(w, `{"id":3,"full_name":"owner/unrelated","private":false,"fork":false,"default_branch":"main"}`)
		case "/search/commits":
			sha := strings.TrimSuffix(strings.TrimPrefix(r.URL.Query().Get("q"), "hash:"), " is:public")
			if !validRelatedSHA(sha) {
				t.Errorf("invalid seed query: %s", r.URL.Query().Get("q"))
			}
			// Search is only a hint: even an exact hash hit must not admit an
			// unrelated repository without reachable Git ancestry.
			fmt.Fprintf(w, `{"total_count":2,"incomplete_results":false,"items":[{"sha":%q,"repository":{"id":2,"full_name":"owner/candidate","private":false,"fork":false}},{"sha":%q,"repository":{"id":3,"full_name":"owner/unrelated","private":false,"fork":false}}]}`, sha, sha)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	p := NewGHProvider(newTestClient(t, srv), AuthStatus{})
	if err := p.ConfigureRelatedDiscovery(true); err != nil {
		t.Fatal(err)
	}
	p.SetCompareBaseline("owner", "upstream", "main", "")
	p.relatedSeeds = func(ctx context.Context, req relatedGitRequest) relatedSeedResult {
		return inspectRelatedSeedsWith(ctx, req, opts)
	}
	p.relatedInspect = func(ctx context.Context, req relatedGitRequest) relatedGitResult {
		return inspectRelatedWith(ctx, req, opts)
	}
	stream, err := p.ListForks(t.Context(), "owner", "upstream")
	if err != nil {
		t.Fatal(err)
	}
	var rows []forge.T1Data
	var report *forge.AcquisitionReport
	for msg := range stream {
		if msg.Err != nil {
			t.Fatal(msg.Err)
		}
		if msg.Report != nil {
			report = msg.Report
		} else {
			rows = append(rows, msg.Fork)
		}
	}
	if len(rows) != 1 || rows[0].ID != "owner/candidate" || !rows[0].IsRelated() || rows[0].Relationship.CommonAncestorSHA != root {
		t.Fatalf("unverified search hint admitted or real ancestry lost: %+v", rows)
	}
	if report == nil || report.UniqueRows != 0 || report.RelatedDiscovery == nil || report.RelatedDiscovery.Candidates != 2 || report.RelatedDiscovery.Status != "searched" || len(report.Related) != 2 {
		t.Fatalf("discovery/native coverage conflated: %+v", report)
	}
	if report.Related[0].Status != "verified" || report.Related[1].Status != "unrelated" {
		t.Fatalf("outcomes: %+v", report.Related)
	}
	compared, err := p.Compare(t.Context(), rows[0], "main")
	if err != nil || !compared.Performed || compared.CompareSource != "local_git" || compared.AheadCount != 1 || compared.BehindCount != 1 {
		t.Fatalf("discovered row did not enter comparison: %+v, %v", compared, err)
	}
}
