package atlas

import (
	"bufio"
	"encoding/json"
	"io"
)

// EquivLedger compares numeric_outputs arrays stored on two unit records.
// It returns missing when either record lacks numeric_outputs.
func EquivLedger(r io.Reader, a, b string, maxAbs float32, maxULP uint32) (string, error) {
	var values = map[string][]float32{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		var rec struct {
			Type    string    `json:"type"`
			ID      string    `json:"unit_id"`
			Outputs []float32 `json:"numeric_outputs"`
		}
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return "", err
		}
		if rec.Type == "unit" && (rec.ID == a || rec.ID == b) {
			values[rec.ID] = rec.Outputs
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	va, oka := values[a]
	vb, okb := values[b]
	if !oka || !okb || va == nil || vb == nil {
		return "missing", nil
	}
	return NumericEquiv(va, vb, maxAbs, maxULP), nil
}
