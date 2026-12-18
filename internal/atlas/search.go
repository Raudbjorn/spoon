package atlas

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// Hit is one unit line whose path, symbol, or fork contains the query.
type Hit struct {
	UnitID     string `json:"unit_id"`
	SourceFork string `json:"source_fork"`
	Path       string `json:"path"`
	Symbol     string `json:"symbol"`
}

// Search reads an atlas.v2 NDJSON stream and returns matching unit records.
func Search(r io.Reader, query string) ([]Hit, error) {
	q := strings.ToLower(query)
	var hits []Hit
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return hits, err
		}
		if rec["type"] != "unit" {
			continue
		}
		path, symbol := firstPath(rec), firstSymbol(rec)
		blob := strings.ToLower(str(rec["source_fork"]) + " " + path + " " + symbol + " " + str(rec["patch_preview"]))
		if q != "" && !strings.Contains(blob, q) {
			continue
		}
		hits = append(hits, Hit{UnitID: str(rec["unit_id"]), SourceFork: str(rec["source_fork"]), Path: path, Symbol: symbol})
	}
	return hits, sc.Err()
}

func firstPath(rec map[string]any) string {
	ops, _ := rec["file_ops"].([]any)
	if len(ops) == 0 {
		return ""
	}
	op, _ := ops[0].(map[string]any)
	return str(op["path"])
}

func firstSymbol(rec map[string]any) string {
	syms, _ := rec["touched_symbols"].([]any)
	if len(syms) == 0 {
		return ""
	}
	return str(syms[0])
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
