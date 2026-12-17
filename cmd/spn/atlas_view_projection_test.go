package main

import (
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestProjectRowsPrefersPatchedSameHead(t *testing.T) {
	cached := forksops.Result{
		Fork: forge.T1Data{ID: "o/cached", DefaultTipSHA: "head"},
		T2: &forge.T2Data{HeadSHA: "head", BaseSHA: "base", AheadCount: 1,
			Diffs: []forge.FileDiff{{Path: "src/a.c", Status: "modified"}}},
	}
	live := forksops.Result{
		Fork: forge.T1Data{ID: "o/live", DefaultTipSHA: "head"},
		T2: &forge.T2Data{HeadSHA: "head", BaseSHA: "base", AheadCount: 1,
			Diffs: []forge.FileDiff{{Path: "src/a.c", Status: "modified", Patch: "@@ -1 +1 @@\n-a\n+b\n"}}},
	}
	clusters := projectRows([]forksops.Result{cached, live}, "")
	if len(clusters) != 1 || len(clusters[0].Units) != 1 {
		t.Fatalf("%+v", clusters)
	}
	if !strings.Contains(clusters[0].Units[0].PatchPreview, "+b") {
		t.Fatalf("cached projection won: %+v", clusters[0].Units[0])
	}
}
