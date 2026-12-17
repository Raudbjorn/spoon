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
