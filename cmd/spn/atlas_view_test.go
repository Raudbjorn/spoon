package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestWriteAtlasViewKeepsPaths(t *testing.T) {
	var buf bytes.Buffer
	err := writeAtlasView(&buf, []forksops.Result{{
		Fork: forge.T1Data{ID: "o/f", DefaultTipSHA: "abc"},
		T2:   &forge.T2Data{HeadSHA: "abc", BaseSHA: "base", AheadCount: 1, Diffs: []forge.FileDiff{{Path: "src/a.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n", Status: "modified"}}},
	}}, "json", "o/r", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"head_path":"src/a.go"`) || !strings.Contains(buf.String(), `"patch_preview"`) || !strings.Contains(buf.String(), `"source_fork":"o/f"`) {
		t.Fatalf("%s", buf.String())
	}
	if !strings.Contains(buf.String(), `"unknown":[]`) || !strings.Contains(buf.String(), `"missing_extension_points":[]`) {
		t.Fatalf("expected computed-empty unknown and missing_extension_points: %s", buf.String())
	}
	if strings.Contains(buf.String(), `"composites"`) || !strings.Contains(buf.String(), `"complete":false`) {
		t.Fatalf("unprobed composites must be omitted and keep complete=false: %s", buf.String())
	}
}

func TestWriteAtlasViewJSONIncompleteWhenGapPresent(t *testing.T) {
	var buf bytes.Buffer
	err := writeAtlasView(&buf, []forksops.Result{{
		Fork: forge.T1Data{ID: "o/f", DefaultTipSHA: "abc"},
	}}, "json", "o/r", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"complete":false`) || !strings.Contains(buf.String(), `"unknown":[`) {
		t.Fatalf("expected incomplete document with unknown gap: %s", buf.String())
	}
}

func TestWriteAtlasViewDedupesHead(t *testing.T) {
	row := forksops.Result{
		Fork: forge.T1Data{ID: "o/a", DefaultTipSHA: "abc"},
		T2:   &forge.T2Data{HeadSHA: "abc", AheadCount: 1, Diffs: []forge.FileDiff{{Path: "src/a.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n"}}},
	}
	other := row
	other.Fork.ID = "o/b"
	clusters := projectRows([]forksops.Result{row, other}, "")
	if len(clusters) != 1 || len(clusters[0].Forks) != 2 || len(clusters[0].Units) == 0 {
		t.Fatalf("%+v", clusters)
	}
}

func TestDigestNamesTheFork(t *testing.T) {
	var buf bytes.Buffer
	err := writeAtlasView(&buf, []forksops.Result{{
		Fork: forge.T1Data{ID: "o/f"},
		T2:   &forge.T2Data{HeadSHA: "abc", AheadCount: 1, Diffs: []forge.FileDiff{{Path: "ggml/src/ggml.c", Patch: "@@ -1 +1 @@ func Quant() {\n-a\n+b\n"}}},
	}}, "digest", "o/r", "")
	if err != nil || !strings.Contains(buf.String(), "ggml/src/ggml.c") || !strings.Contains(buf.String(), "o/f") {
		t.Fatalf("%v %s", err, buf.String())
	}
}
