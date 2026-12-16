package atlas

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func files(spec ...forge.FileDiff) []forge.FileDiff { return spec }

func TestMixedForkDropsOnlyNoise(t *testing.T) {
	kept, dropped := Fingerprints(files(
		forge.FileDiff{Path: "pkg/socks.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n"},
		forge.FileDiff{Path: ".github/workflows/ci.yml", Patch: "@@ -1 +1 @@ name: build\n-a\n+b\n"},
		forge.FileDiff{Path: "go.sum", Patch: "@@ -1 +1 @@\n-a\n+b\n"},
		forge.FileDiff{Path: "go.mod", Patch: "@@ -1 +1 @@ module x\n-replace example.com/old => ../old\n+replace example.com/new => ../new\n"},
	))
	var source, ci bool
	for _, fp := range kept {
		if fp.Dropped {
			t.Fatal("dropped slice kept")
		}
		if fp.Kind == "source" {
			source = true
			if fp.HasTests == nil || *fp.HasTests {
				t.Fatal("source slice claimed tests")
			}
		}
		if fp.Kind == "ci" {
			ci = true
		}
		for _, p := range fp.Paths {
			if p == "go.sum" || p == "go.mod" {
				t.Fatalf("noise path kept: %s", p)
			}
		}
	}
	if !source || !ci {
		t.Fatalf("kept %+v dropped %+v", kept, dropped)
	}
	if len(dropped) == 0 {
		t.Fatal("noise slice was not dropped")
	}
}

func TestLockfileDoesNotJoinSource(t *testing.T) {
	kept, dropped := Fingerprints(files(
		forge.FileDiff{Path: "pkg/a.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n"},
		forge.FileDiff{Path: "go.sum", Patch: "@@ -1 +1 @@\n-a\n+b\n"},
	))
	for _, fp := range kept {
		for _, p := range fp.Paths {
			if p == "go.sum" {
				t.Fatal("lockfile joined the source slice")
			}
		}
	}
	if len(dropped) != 1 || dropped[0].Kind != "lockfile" {
		t.Fatalf("dropped %+v", dropped)
	}
}

func TestRequirePlusReplaceIsNotDropped(t *testing.T) {
	kept, dropped := Fingerprints(files(
		forge.FileDiff{Path: "go.mod", Patch: "@@ -0,0 +1,4 @@\n+require (\n+example.com/socks v1.2.3\n+replace example.com/socks => ../socks\n+)\n"},
	))
	if len(dropped) != 0 || len(kept) != 1 || len(kept[0].DepDelta) != 1 || kept[0].DepDelta[0] != "example.com/socks v1.2.3" {
		t.Fatalf("kept %+v dropped %+v", kept, dropped)
	}
}

func TestHelpersFileIsNotATest(t *testing.T) {
	kept, _ := Fingerprints(files(
		forge.FileDiff{Path: "pkg/test_helpers.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n"},
	))
	if len(kept) != 1 || kept[0].Kind == "test" || kept[0].HasTests == nil || *kept[0].HasTests {
		t.Fatalf("%+v", kept)
	}
}
