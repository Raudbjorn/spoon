package github

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareEscapesRefs(t *testing.T) {
	const want = "/repos/team/repo/compare/topic%2Fbase%23v1...alice:fix%2F100%25%3Aone%3F"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != want {
			t.Errorf("compare target %q, want %q", r.RequestURI, want)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)
	if _, err := c.FetchCompare(t.Context(), "team", "repo", "topic/base#v1", "alice", "fix/100%:one?"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.FetchCompareDiff(t.Context(), "team", "repo", "topic/base#v1", "alice", "fix/100%:one?"); err != nil {
		t.Fatal(err)
	}
}
