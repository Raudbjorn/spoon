package atlas

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"
)

func TestLedgerFixtureInvariants(t *testing.T) {
	intp := func(v int) *int { return &v }
	units := []ChangeUnit{
		{UnitID: "u-a", SourceFork: "o/a", HeadSHA: "head-a", PatchPreview: "diff --git a/a.c b/a.c\n", FileOps: []FileOp{{HeadPath: "a.c", Op: OpModify}}, FileSpans: []FileSpan{{Path: "a.c", HeadStart: intp(1), HeadEnd: intp(1)}}},
		{UnitID: "u-b", SourceFork: "o/b", HeadSHA: "head-b", PatchPreview: "diff --git a/b.c b/b.c\n", FileOps: []FileOp{{HeadPath: "b.c", Op: OpAdd}}, FileSpans: []FileSpan{{Path: "b.c", HeadStart: intp(1), HeadEnd: intp(1)}}},
	}
	var out bytes.Buffer
	if err := WriteLedger(&out, LedgerMeta{TargetRepo: "up/r", SocialDisabled: true}, []Cluster{{HeadSHA: "head-a", Forks: []string{"o/a"}, Units: units[:1]}, {HeadSHA: "head-b", Forks: []string{"o/b"}, Units: units[1:]}}); err != nil {
		t.Fatal(err)
	}
	var trailer map[string]any
	sc := bufio.NewScanner(&out)
	unitsSeen := 0
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		if rec["type"] == "unit" {
			unitsSeen++
			for _, field := range []string{"unit_id", "source_fork", "head_sha", "file_ops", "file_spans", "patch_preview"} {
				if rec[field] == nil {
					t.Fatalf("unit missing %s: %v", field, rec)
				}
			}
		}
		if rec["type"] == "stream_end" {
			trailer = rec
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if unitsSeen != 2 || trailer == nil {
		t.Fatalf("units=%d trailer=%v", unitsSeen, trailer != nil)
	}
	inv, ok := trailer["invariants"].(map[string]any)
	if !ok || inv["unit_id_collisions"] != float64(0) || inv["units_missing_head_sha"] != float64(0) || inv["unattributed_gaps"] != float64(0) {
		t.Fatalf("invariants=%v", trailer["invariants"])
	}
}
