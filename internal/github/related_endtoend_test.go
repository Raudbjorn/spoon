package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

// Both frontends acquire through these methods; use real Git rather than a
// canned proof so admission and the later comparison must agree on identity.
func TestRelatedAcquisitionToLocalComparison(t *testing.T) {
	upstream := relatedFixtureRepo(t)
	candidate := relatedFixtureClone(t, upstream)
	head := relatedFixtureCommit(t, candidate, "feature.go", "package feature\n", "new feature")
	for _, bounded := range []bool{false, true} {
		t.Run(fmt.Sprint(bounded), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/graphql":
					fmt.Fprint(w, `{"data":{"r0":{"forkCount":0,"forks":{"totalCount":0,"nodes":[]}},"rateLimit":{"limit":5000,"remaining":4999,"cost":1}}}`)
				case "/repos/owner/upstream/forks":
					fmt.Fprint(w, `[]`)
				case "/repos/owner/upstream":
					fmt.Fprint(w, `{"id":1,"full_name":"owner/upstream","private":false,"default_branch":"main"}`)
				case "/repos/owner/candidate":
					fmt.Fprint(w, `{"id":2,"full_name":"owner/candidate","private":false,"fork":false,"default_branch":"main"}`)
				default:
					t.Errorf("unexpected network comparison: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			client := newTestClient(t, srv)
			if bounded {
				client = newTestClientGQL(t, srv)
			}
			p := NewGHProvider(client, AuthStatus{})
			if err := p.ConfigureRelatedRepos([]string{"owner/candidate"}); err != nil {
				t.Fatal(err)
			}
			p.SetCompareBaseline("owner", "upstream", "main", "")
			_, opts := relatedFixtureRequest(upstream, candidate)
			p.relatedInspect = func(ctx context.Context, req relatedGitRequest) relatedGitResult {
				return inspectRelatedWith(ctx, req, opts)
			}
			var rows <-chan forge.ForkMsg
			var err error
			if bounded {
				rows, err = p.ListForksBounded(context.Background(), "owner", "upstream", forge.BoundedOptions{MaxNodes: 10, MaxDepth: 2, MaxPages: 10, MaxElapsed: time.Second})
			} else {
				rows, err = p.ListForks(context.Background(), "owner", "upstream")
			}
			if err != nil {
				t.Fatal(err)
			}
			var admitted []forge.T1Data
			for row := range rows {
				if row.Err != nil {
					t.Fatal(row.Err)
				}
				if row.Report == nil {
					admitted = append(admitted, row.Fork)
				}
			}
			if len(admitted) != 1 || !admitted[0].IsRelated() {
				t.Fatalf("admitted=%+v", admitted)
			}
			comparison, err := p.Compare(context.Background(), admitted[0], "main")
			if err != nil || !comparison.Performed || comparison.HeadSHA != head || comparison.AheadCount != 1 || comparison.BehindCount != 0 || len(comparison.Diffs) != 1 {
				t.Fatalf("comparison=%+v err=%v", comparison, err)
			}
		})
	}
}
