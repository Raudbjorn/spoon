package atlas

import (
	"context"
	"os/exec"
	"strings"
)

// PatchID is git patch-id --stable. An empty patch has an empty id.
func PatchID(ctx context.Context, patch string) (string, error) {
	if strings.TrimSpace(patch) == "" {
		return "", nil
	}
	cmd := exec.CommandContext(ctx, "git", "patch-id", "--stable")
	cmd.Stdin = strings.NewReader(patch)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", nil
	}
	return fields[0], nil
}

// MarkUpstream sets classification to upstream_sync when the unit's patch-id
// is in the upstream set. Other units are left alone.
func MarkUpstream(ctx context.Context, units []ChangeUnit, upstream map[string]bool) error {
	if len(upstream) == 0 {
		return nil
	}
	for i := range units {
		id, err := PatchID(ctx, units[i].PatchPreview)
		if err != nil {
			return err
		}
		if id != "" && upstream[id] {
			units[i].Classification = "upstream_sync"
		}
	}
	return nil
}
