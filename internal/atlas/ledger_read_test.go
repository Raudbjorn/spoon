package atlas

import (
	"strings"
	"testing"
)

func TestReadUnitsKeepsRenameBasePath(t *testing.T) {
	units := ledgerUnits(t, Project(composeFork()).Units)
	var found bool
	for _, u := range units {
		for _, op := range u.FileOps {
			if op.Op == OpRename {
				found = true
				if op.BasePath != "old/r.txt" || op.HeadPath != "new/r.txt" {
					t.Fatalf("rename op = %+v", op)
				}
			}
		}
	}
	if !found {
		t.Fatal("no rename op projected")
	}
}

// Ledgers written before base_path existed must not claim a renamed file kept its name.
func TestReadUnitsLeavesUnknownRenameBaseEmpty(t *testing.T) {
	line := `{"type":"unit","unit_id":"u1","file_ops":[{"path":"ggml-sycl/x.cpp","op":"rename"}]}` + "\n"
	units, err := ReadUnits(strings.NewReader(line))
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 1 || units[0].FileOps[0].BasePath != "" || units[0].FileOps[0].HeadPath != "ggml-sycl/x.cpp" {
		t.Fatalf("%+v", units)
	}
}

func TestPortingDossierSeesRenameSource(t *testing.T) {
	unit := ChangeUnit{UnitID: "u1", FileOps: []FileOp{{Op: OpRename, BasePath: "ggml-cuda/x.cu", HeadPath: "ggml-sycl/x.cpp"}}}
	units := ledgerUnits(t, []ChangeUnit{unit})
	got := PortingDossier(units, []string{"cuda"}, "sycl")
	if len(got.Have) != 1 {
		t.Fatalf("rename from cuda dropped from dossier: %+v", got)
	}
}

// Every ledger reader accepts the same line length, so a large payload that
// compose accepts does not break search or validate.
func TestLedgerReadersShareLineLimit(t *testing.T) {
	payload := strings.Repeat("x", 9<<20)
	line := `{"type":"unit","unit_id":"u1","touched_symbols":["needle"],"patch_payload":"` + payload + `"}` + "\n"
	if _, err := ReadUnits(strings.NewReader(line)); err != nil {
		t.Fatalf("ReadUnits: %v", err)
	}
	if _, err := Search(strings.NewReader(line), "needle"); err != nil {
		t.Fatalf("Search: %v", err)
	}
}
