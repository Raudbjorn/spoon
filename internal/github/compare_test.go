package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestFetchCompare_PathEscape verifies that branch names containing special
// characters (colons, question marks, brackets, slashes) are properly escaped
// in the compare API path. Colons are particularly important: the compare URL
// format uses ":" as the delimiter between forkOwner and forkBranch, so an
// unescaped colon in a branch name would create ambiguity.
func TestFetchCompare_PathEscape(t *testing.T) {
	tests := []struct {
		name         string
		parentBranch string
		forkBranch   string
		wantContains string
	}{
		{
			name:         "colon in fork branch",
			parentBranch: "main",
			forkBranch:   "weird:name",
			wantContains: "weird%3Aname",
		},
		{
			name:         "question mark in parent branch",
			parentBranch: "feat?test",
			forkBranch:   "main",
			wantContains: "feat%3Ftest",
		},
		{
			name:         "bracket in branch",
			parentBranch: "main",
			forkBranch:   "feature[1]",
			wantContains: "feature%5B1%5D",
		},
		{
			name:         "slash in fork branch",
			parentBranch: "main",
			forkBranch:   "weird/name",
			wantContains: "weird%2Fname",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedPath = r.URL.EscapedPath()
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`{}`))
			}))
			defer srv.Close()

			c := newTestClient(t, srv)

			_, err := c.FetchCompare(context.Background(), "owner", "repo", tt.parentBranch, "fork-owner", tt.forkBranch)
			if err != nil {
				t.Fatalf("FetchCompare failed: %v", err)
			}

			if !strings.Contains(capturedPath, tt.wantContains) {
				t.Errorf("path %q does not contain escaped sequence %q", capturedPath, tt.wantContains)
			}
		})
	}
}
