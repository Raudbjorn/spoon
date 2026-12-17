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
		out = append(out, u)
	}
	return out, sc.Err()
}
