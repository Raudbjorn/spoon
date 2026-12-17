package atlas

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Compose emits a composite only when the probe reports a clean merge.
func Compose(ids []string, module, adjacency string, probe func(a, b string) ReplayStatus) []CompositeFeature {
	if probe == nil || len(ids) < 2 {
		return nil
	}
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if probe(ids[i], ids[j]) != ReplayClean {
				return nil
			}
		}
	}
	coupled := adjacency == "import" || adjacency == "package"
	return []CompositeFeature{{ID: ids[0] + "+" + ids[1], MemberIDs: ids, Module: module, Adjacency: adjacency, ReplayStatus: ReplayClean, MDGCoupled: &coupled}}
}

type ComposeResult struct {
	PatchFiles []string `json:"patch_files"`
	Status     string   `json:"status"`
	Conflict   string   `json:"conflict,omitempty"`
}

// ComposeLedger applies selected unit payloads cumulatively in a detached
// temporary worktree. The caller's checkout is never modified.
func ComposeLedger(ctx context.Context, repo, outDir string, units []ChangeUnit, ids []string) (ComposeResult, error) {
	if repo == "" {
		return ComposeResult{}, fmt.Errorf("compose requires a checkout")
	}
	by := map[string]ChangeUnit{}
	for _, u := range units {
		by[u.UnitID] = u
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ComposeResult{}, err
	}
	work, err := os.MkdirTemp("", "spoon-compose-")
	if err != nil {
		return ComposeResult{}, err
	}
	defer os.RemoveAll(work)
	add := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "--detach", work, "HEAD")
	add.Env = sanitizedGitEnv()
	if out, err := add.CombinedOutput(); err != nil {
		return ComposeResult{}, fmt.Errorf("worktree: %w: %s", err, out)
	}
	defer func() {
		rm := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", work)
		rm.Env = sanitizedGitEnv()
		_ = rm.Run()
	}()
	result := ComposeResult{Status: "clean"}
	for i, id := range ids {
		u, ok := by[id]
		if !ok || u.PatchPayload == "" && u.PatchPreview == "" {
			return result, fmt.Errorf("unit %s has no patch payload", id)
		}
		payload := u.PatchPayload
		if payload == "" {
			payload = u.PatchPreview
		}
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		path := filepath.Join(outDir, fmt.Sprintf("%02d-%s.patch", i+1, short))
		if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
			return result, err
		}
		result.PatchFiles = append(result.PatchFiles, path)
		cmd := exec.CommandContext(ctx, "git", "-C", work, "apply", "--index")
		cmd.Env = sanitizedGitEnv()
		cmd.Stdin = strings.NewReader(payload)
		if out, err := cmd.CombinedOutput(); err != nil {
			result.Status = "conflict"
			result.Conflict = string(out)
			return result, nil
		}
	}
	return result, nil
}
