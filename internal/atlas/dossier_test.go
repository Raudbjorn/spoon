package atlas

import "testing"

func TestPortingDossierMissingSYCL(t *testing.T) {
	units := []ChangeUnit{
		{UnitID: "cu", FileOps: []FileOp{{HeadPath: "ggml/src/ggml-cuda/fattn.cu", Op: OpModify}}},
		{UnitID: "mt", FileOps: []FileOp{{HeadPath: "ggml/src/ggml-metal/ggml-metal.metal", Op: OpModify}}},
	}
	got := PortingDossier(units, []string{"cuda", "metal"}, "sycl")
	if !got.Missing || len(got.Have) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestPortingDossierHandlesRenameDedupeAndNoCrossPathConcat(t *testing.T) {
	units := []ChangeUnit{
		{UnitID: "ren", FileOps: []FileOp{{Op: OpRename, BasePath: "ggml-cuda/x.cu", HeadPath: "ggml-sycl/x.cpp"}}},
		// Joining HeadPath+BasePath without a separator would form "cuda".
		{UnitID: "boundary", FileOps: []FileOp{{Op: OpRename, BasePath: "da/file.txt", HeadPath: "src/cu"}}},
	}
	got := PortingDossier(units, []string{"CUDA", "cuda", " "}, "SYCL")
	if got.Missing {
		t.Fatalf("rename targeting sycl should clear Missing: %+v", got)
	}
	if len(got.Have) != 1 || got.Have[0].UnitID != "ren" {
		t.Fatalf("expected only [ren] once, got %+v", got.Have)
	}
}
