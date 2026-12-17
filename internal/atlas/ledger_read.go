package atlas

import (
	"bufio"
	"encoding/json"
	"io"
)

// ReadUnits decodes unit records from an atlas.v2 ledger.
func ReadUnits(r io.Reader) ([]ChangeUnit, error) {
	var out []ChangeUnit
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 64<<20)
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
		if len(u.FileOps) == 0 || allEmptyFileOps(u.FileOps) {
			var shaped struct {
				FileOps []struct {
					Path string `json:"path"`
					Op   string `json:"op"`
				} `json:"file_ops"`
			}
			if err := json.Unmarshal(sc.Bytes(), &shaped); err != nil {
				return nil, err
			}
			u.FileOps = nil
			for _, op := range shaped.FileOps {
				f := FileOp{Op: op.Op, HeadPath: op.Path, BasePath: op.Path}
				if op.Op == OpAdd {
					f.BasePath = ""
				}
				if op.Op == OpDelete {
					f.HeadPath = ""
				}
				u.FileOps = append(u.FileOps, f)
			}
		}
		out = append(out, u)
	}
	return out, sc.Err()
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
