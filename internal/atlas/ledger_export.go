package atlas

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ComposeFromLedger writes patch_preview for each requested unit id.
// Missing ids are returned. It does not run git.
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
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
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
		preview, _ := rec["patch_preview"].(string)
		if preview == "" {
			continue
		}
		n++
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		name := fmt.Sprintf("%02d-%s.patch", n, short)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(preview), 0o644); err != nil {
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
