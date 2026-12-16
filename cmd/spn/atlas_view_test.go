package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestWriteAtlasViewOmitsUncomputedFields(t *testing.T) {
	var buf bytes.Buffer
	err := writeAtlasView(&buf, []forksops.Result{{
		Fork: forge.T1Data{ID: "o/f"},
		T2:   &forge.T2Data{HeadSHA: "abc", Diffs: []forge.FileDiff{{Path: "a.go", Patch: "@@ -1 +1 @@ func Dial() {\n-a\n+b\n"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(buf.Bytes()) || !bytes.Contains(buf.Bytes(), []byte(`"schema_version":"atlas.v1"`)) {
		t.Fatalf("%s", buf.String())
	}
	if bytes.Contains(buf.Bytes(), []byte("hunk_disjoint")) || bytes.Contains(buf.Bytes(), []byte(`"has_tests"`)) {
		t.Fatalf("unset field emitted: %s", buf.String())
	}
}
