package atlas

import "testing"

func TestPairwiseOverlap(t *testing.T) {
	units := []ChangeUnit{
		{UnitID: "a", FileOps: []FileOp{{HeadPath: "ggml/src/ggml-cuda/fattn.cu", Op: OpModify}}},
		{UnitID: "b", FileOps: []FileOp{{HeadPath: "ggml/src/ggml-cuda/fattn.cu", Op: OpModify}}},
		{UnitID: "c", FileOps: []FileOp{{HeadPath: "src/llama-kv-cache.cpp", Op: OpModify}}},
	}
	got := Pairwise(units)
	if len(got) != 3 {
		t.Fatalf("%d pairs", len(got))
	}
	if got[0].Status != "path_overlap" || got[0].Paths[0] != "ggml/src/ggml-cuda/fattn.cu" {
		t.Fatalf("overlap: %+v", got[0])
	}
	if got[1].Status != "compatible" || got[2].Status != "compatible" {
		t.Fatalf("%+v", got[1:])
	}
}
