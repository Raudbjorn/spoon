package atlas

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestLedgerOrderAndConservation(t *testing.T) {
	head := "69d8e4be472491a0b3c4d5e6f708192a3b4c5d6e"
	clusters := []Cluster{
		{HeadSHA: head, Forks: []string{"giveen/llama-cpp-turboquant", "LogicDaemon/llama-cpp-turboquant"}, Ahead: 4, Behind: 2, Branch: "master",
			Units: []ChangeUnit{{
				UnitID: "u1", SourceFork: "giveen/llama-cpp-turboquant", HeadSHA: head, MergeBaseSHA: "base",
				Granularity: GranularityHeader, Classification: "source",
				FileOps:      []FileOp{{Op: OpModify, HeadPath: "src/llama-kv-cache.cpp"}},
				FileSpans:    []FileSpan{{Path: "src/llama-kv-cache.cpp", HeadStart: intPtr(10)}},
				PatchPreview: "@@ -1 +1 @@\n-a\n+b\n", PatchOID: "abc",
				UpstreamAnchors: []Anchor{{Path: "src/llama-kv-cache.cpp", Symbol: "seq_rm", Kind: "header"}},
			}}},
		{HeadSHA: "behindheadbehindheadbehindheadbehind", Forks: []string{"idle/llama-cpp-turboquant"}, Reason: "behind_only", Behind: 14},
		{Forks: []string{"gone/llama-cpp-turboquant"}, Reason: "not_compared"},
	}
	var buf bytes.Buffer
	if err := WriteLedger(&buf, LedgerMeta{TargetRepo: "TheTom/llama-cpp-turboquant", SocialDisabled: true}, clusters); err != nil {
		t.Fatal(err)
	}
	var types []string
	var meta map[string]any
	lines := 0
	sc := bufio.NewScanner(&buf)
	for sc.Scan() {
		lines++
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		types = append(types, rec["type"].(string))
		if rec["type"] == "meta" {
			meta = rec
			if rec["schema_version"] != "atlas.v2" {
				t.Fatalf("schema %v", rec["schema_version"])
			}
		}
		if rec["type"] == "gap" && rec["source_fork"] == "" {
			t.Fatalf("unattributed gap %s", sc.Text())
		}
		if rec["type"] == "unit" {
			ops, _ := rec["file_ops"].([]any)
			if len(ops) == 0 || rec["cluster_id"] == "" || rec["patch_oid"] == "" {
				t.Fatalf("thin unit %s", sc.Text())
			}
		}
	}
	joined := strings.Join(types, ",")
	if !strings.HasPrefix(joined, "meta,fork_disposition,fork_cluster,unit") || !strings.HasSuffix(joined, "gap,stream_end") {
		t.Fatalf("order %s", joined)
	}
	census := meta["census"].(map[string]any)
	if census["forks_discovered"].(float64) != 4 {
		t.Fatalf("census %v", census)
	}
	if lines < 6 {
		t.Fatalf("lines %d", lines)
	}
}
