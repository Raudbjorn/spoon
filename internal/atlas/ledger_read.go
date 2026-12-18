package atlas

import (
	"bufio"
	"encoding/json"
	"io"
)

// MaxLedgerLineBytes is the longest ledger record any reader accepts. Every
// ledger reader uses it, so a ledger one command writes or accepts is never
// rejected by another for line length.
const MaxLedgerLineBytes = 64 << 20

// newLedgerScanner returns a line scanner sized for ledger records.
func newLedgerScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), MaxLedgerLineBytes)
	return sc
}

// ReadUnits decodes unit records from an atlas.v2 ledger.
func ReadUnits(r io.Reader) ([]ChangeUnit, error) {
	var out []ChangeUnit
	sc := newLedgerScanner(r)
	for sc.Scan() {
		var entry struct {
			Type         string `json:"type"`
			PatchPayload string `json:"patch_payload"`
			ChangeUnit
		}
		if err := json.Unmarshal(sc.Bytes(), &entry); err != nil {
			return nil, err
		}
		if entry.Type != "unit" {
			continue
		}
		u := entry.ChangeUnit
		u.PatchPayload = entry.PatchPayload
		var shaped struct {
			FileOps []struct {
				Path     string `json:"path"`
				Op       string `json:"op"`
				BasePath string `json:"base_path"`
			} `json:"file_ops"`
		}
		if err := json.Unmarshal(sc.Bytes(), &shaped); err != nil {
			return nil, err
		}
		if ledgerShapedOps(shaped.FileOps) || allEmptyFileOps(u.FileOps) {
			u.FileOps = nil
			for _, op := range shaped.FileOps {
				f := FileOp{Op: op.Op, HeadPath: op.Path, BasePath: op.Path}
				switch op.Op {
				case OpAdd:
					f.BasePath = ""
				case OpDelete:
					f.HeadPath = ""
				case OpRename:
					// The ledger records the pre-rename path as base_path. An
					// older ledger without it leaves the base unknown rather
					// than claiming the file kept its name.
					f.BasePath = op.BasePath
				}
				u.FileOps = append(u.FileOps, f)
			}
		}
		out = append(out, u)
	}
	return out, sc.Err()
}

// ledgerShapedOps reports whether file_ops use the ledger's {path, op} shape.
func ledgerShapedOps(ops []struct {
	Path     string `json:"path"`
	Op       string `json:"op"`
	BasePath string `json:"base_path"`
}) bool {
	for _, op := range ops {
		if op.Path != "" {
			return true
		}
	}
	return false
}

func allEmptyFileOps(ops []FileOp) bool {
	if len(ops) == 0 {
		return true
	}
	for _, op := range ops {
		if op.HeadPath != "" || op.BasePath != "" {
			return false
		}
	}
	return true
}
