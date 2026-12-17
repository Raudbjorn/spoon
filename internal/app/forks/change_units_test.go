package forks

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestSplitRepoArg(t *testing.T) {
	cases := []struct {
		input, owner, repo string
	}{
		{"owner/repo", "owner", "repo"},
		{"owner/team/repo", "owner/team", "repo"},
		{"repo", "", ""},
		{"/owner/repo", "", ""},
		{"owner//repo", "", ""},
		{"owner/", "", ""},
	}
	for _, tc := range cases {
		owner, repo := SplitRepoArg(tc.input)
		if owner != tc.owner || repo != tc.repo {
			t.Errorf("SplitRepoArg(%q) = %q/%q, want %q/%q", tc.input, owner, repo, tc.owner, tc.repo)
		}
	}
}

func TestChangeUnitsMarksUnavailableComparison(t *testing.T) {
	got := ChangeUnits(forksops.Result{}, "seed/repo")
	if got["complete"] != false {
		t.Fatalf("complete = %#v, want false", got["complete"])
	}
	unknown, ok := got["unknown"].([]atlas.Gap)
	if !ok || len(unknown) != 1 || unknown[0].Reason != "comparison unavailable" {
		t.Fatalf("unknown = %#v", got["unknown"])
	}
}
