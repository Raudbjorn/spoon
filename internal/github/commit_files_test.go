package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCommitFiles_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/repos/foo/bar/commits/abc1234") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"sha": "abc1234",
			"files": [
				{"filename": "internal/auth/token.go", "additions": 12, "deletions": 3},
				{"filename": "", "additions": 1, "deletions": 0},
				{"filename": "docs/auth.md", "additions": 4, "deletions": 0}
			]
		}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	got, err := c.CommitFiles(context.Background(), "foo", "bar", "abc1234")
	if err != nil {
		t.Fatalf("CommitFiles: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d files, want 2 (empty filename dropped): %+v", len(got), got)
	}
	if got[0].Path != "internal/auth/token.go" || got[0].Additions != 12 || got[0].Deletions != 3 {
		t.Errorf("file[0] = %+v", got[0])
	}
}

func TestCommitFiles_NotFoundIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	got, err := c.CommitFiles(context.Background(), "foo", "bar", "gone000")
	if err != nil || got != nil {
		t.Errorf("404 must be (nil, nil), got (%+v, %v)", got, err)
	}
}

func TestCommitFiles_EmptySHA(t *testing.T) {
	c := &Client{}
	got, err := c.CommitFiles(context.Background(), "foo", "bar", "")
	if err != nil || got != nil {
		t.Errorf("empty sha must be (nil, nil), got (%+v, %v)", got, err)
	}
}
