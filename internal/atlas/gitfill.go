package atlas

import (
	"bytes"
	"context"
	"os/exec"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// FillMissingPatches overlays a local git diff onto files whose compare
// response omitted the patch. Files that already have a patch are kept.
func FillMissingPatches(ctx context.Context, repo, base, head string, diffs []forge.FileDiff) ([]forge.FileDiff, error) {
	if repo == "" || base == "" || head == "" {
		return diffs, nil
	}
	need := false
	for _, d := range diffs {
		if d.Patch == "" {
			need = true
			break
		}
	}
	if !need && len(diffs) > 0 {
		return diffs, nil
	}
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "diff", "--find-renames", "--unified=3", base, head)
	out, err := cmd.Output()
	if err != nil {
		return diffs, err
	}
	// The local fallback must not inherit GitHub's compare-size ceiling; the
	// output is already bounded to one fork and parsed sequentially.
	parsed, err := unidiff.Parse(bytes.NewReader(out), 256<<20)
	if err != nil {
		return diffs, err
	}
	byPath := map[string]forge.FileDiff{}
	for _, f := range parsed {
		byPath[f.Path] = f
	}
	if len(diffs) == 0 {
		return parsed, nil
	}
	for i := range diffs {
		if diffs[i].Patch != "" {
			continue
		}
		if f, ok := byPath[diffs[i].Path]; ok {
			diffs[i].Patch = f.Patch
			diffs[i].PatchSource = "local_git"
		}
	}
	return diffs, nil
}
