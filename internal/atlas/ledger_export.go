package atlas

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ComposeFromLedger writes patch_payload (falling back to patch_preview on
// legacy ledgers) for each requested unit id. Missing ids are returned. It does
// not run git.
func safeUnitID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\\`) {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func ComposeFromLedger(r io.Reader, dir string, ids []string) ([]string, error) {
	for _, id := range ids {
		if !safeUnitID(id) {
			return nil, fmt.Errorf("invalid unit id %q", id)
		}
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	found := map[string]bool{}
	sc := newLedgerScanner(r)
	n := 0
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return nil, err
		}
		if rec["type"] != "unit" {
			continue
		}
		id, _ := rec["unit_id"].(string)
		if !want[id] {
			continue
		}
		patch, _ := rec["patch_payload"].(string)
		if patch == "" {
			patch, _ = rec["patch_preview"].(string)
		}
		if patch == "" {
			continue
		}
		n++
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		name := fmt.Sprintf("%02d-%s.patch", n, short)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(patch), 0o644); err != nil {
			return nil, err
		}
		found[id] = true
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var missing []string
	for _, id := range ids {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	return missing, nil
}
