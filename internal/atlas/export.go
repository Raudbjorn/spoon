package atlas

import (
	"fmt"
	"os"
	"path/filepath"
)

// ExportPatches writes one file per selected unit, preferring PatchPayload and
// falling back to PatchPreview when no payload is present. Missing ids are
// returned. Invalid/traversal unit ids fail before any files are written.
func ExportPatches(dir string, units []ChangeUnit, ids []string) ([]string, error) {
	for _, id := range ids {
		if !safeUnitID(id) {
			return nil, fmt.Errorf("invalid unit id %q", id)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	by := map[string]ChangeUnit{}
	for _, u := range units {
		by[u.UnitID] = u
	}
	var missing []string
	for i, id := range ids {
		u, ok := by[id]
		payload := ""
		if ok {
			payload = u.PatchPayload
			if payload == "" {
				payload = u.PatchPreview
			}
		}
		if !ok || payload == "" {
			missing = append(missing, id)
			continue
		}
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		name := fmt.Sprintf("%02d-%s.patch", i+1, short)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(payload), 0o644); err != nil {
			return missing, err
		}
	}
	return missing, nil
}
