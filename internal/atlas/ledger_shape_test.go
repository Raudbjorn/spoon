package atlas

import (
	"bytes"
	"strings"
	"testing"
)

func TestWrittenLedgerMatchesContract(t *testing.T) {
	intp := func(v int) *int { return &v }
	tru := true
	unit := ChangeUnit{
		UnitID: "u1", SourceFork: "o/a", HeadSHA: "0123456789012345678901234567890123456789",
		MergeBaseSHA: "abcdefabcdefabcdefabcdefabcdefabcdefabcd",
		CommitSHAs:   []string{"19a0b1c2d3e4"},
		Granularity:  "ast_symbol", Classification: "novel_feature",
		FileOps:           []FileOp{{Op: "add", HeadPath: "ggml/src/ggml-sycl/turbo-quant.hpp"}},
		FileSpans:         []FileSpan{{Path: "ggml/src/ggml-sycl/turbo-quant.hpp", HeadStart: intp(1), HeadEnd: intp(214)}},
		UpstreamAnchors:   []Anchor{{Path: "ggml/src/ggml-sycl/fattn-vec.hpp", Symbol: "flash_attn_ext_vec_f32", Kind: "regex"}},
		NewExportsOrFlags: []string{"GGML_SYCL_TURBO_KV"},
		HasTests:          &tru,
		PatchPreview:      "@@ -0,0 +1,2 @@\n+int x;\n",
		PatchLines:        intp(2),
		PatchTruncated:    &tru,
		PatchOID:          "sha256:deadbeef",
	}
	cluster := Cluster{
		HeadSHA: "0123456789012345678901234567890123456789", Forks: []string{"o/a"},
		Units: []ChangeUnit{unit}, Branch: "master",
		MergeBase: "abcdefabcdefabcdefabcdefabcdefabcdefabcd", Ahead: 3,
		FilteredPaths: []string{"cmake-build-debug/a.o", "cmake-build-debug/b.o"},
	}
	orphan := Cluster{
		HeadSHA: "1111111111111111111111111111111111111111", Forks: []string{"o/b"},
		Gaps: []Gap{{SourceFork: "o/b", HeadSHA: "1111111111111111111111111111111111111111", Stage: "discover", Reason: "fork_inaccessible"}},
	}
	var buf bytes.Buffer
	if err := WriteLedger(&buf, LedgerMeta{
		TargetRepo: "TheTom/llama-cpp-turboquant", TargetDefaultBranch: "master",
		TargetHeadSHA:      "fedcbafedcbafedcbafedcbafedcbafedcbafedc",
		SubtractedUpstream: "ggml-org/llama.cpp", SubtractedRef: "master",
		ReplayRepo: "Raudbjorn/ggml-llama.cpp", ReplayRef: "a276d32747",
	}, []Cluster{cluster, orphan}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`"target_default_branch"`, `"target_head_sha"`, `"subtracted_upstream"`, `"replay_target"`,
		`"forks_ahead"`, `"fatal_gap_forks"`, `"completeness_note"`,
		`"commit_shas"`, `"upstream_anchors"`, `"new_exports_or_flags"`, `"patch_truncated"`,
		`"head_lines"`, `"cmake-build-debug/**"`, `"detail"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in ledger:\n%s", want, out)
		}
	}
	problems, err := ValidateLedger(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("emitted ledger violates contract: %v", problems)
	}
}
