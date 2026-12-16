package atlas

import (
	"bufio"
	"encoding/json"
	"io"
)

// TextEquiv reports whether two unit patch previews are the same text.
// It does not execute either patch or measure numeric error.
func TextEquiv(r io.Reader, a, b string) (string, error) {
	got := map[string]string{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return "", err
		}
		if rec["type"] != "unit" {
			continue
		}
		id, _ := rec["unit_id"].(string)
		if id == a || id == b {
			preview, _ := rec["patch_preview"].(string)
			got[id] = preview
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	if _, ok := got[a]; !ok {
		return "missing", nil
	}
	if _, ok := got[b]; !ok {
		return "missing", nil
	}
	if got[a] == got[b] {
		return "text_identical", nil
	}
	return "text_divergent", nil
}
