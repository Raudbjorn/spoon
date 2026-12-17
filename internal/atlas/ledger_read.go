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
		var raw json.RawMessage
		if err := json.Unmarshal(sc.Bytes(), &raw); err != nil {
			return nil, err
		}
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &kind); err != nil {
			return nil, err
		}
		if kind.Type != "unit" {
			continue
		}
		var u ChangeUnit
		if err := json.Unmarshal(raw, &u); err != nil {
			return nil, err
		}
		if len(u.FileOps) == 0 || allEmptyFileOps(u.FileOps) {
			var shaped struct {
				FileOps []struct {
					Path string `json:"path"`
					Op   string `json:"op"`
				} `json:"file_ops"`
			}
			if err := json.Unmarshal(raw, &shaped); err != nil {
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
