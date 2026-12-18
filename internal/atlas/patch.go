package atlas

import (
	"fmt"
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// Patch is a preview excerpt plus the uncapped hunk count. A missing source
// patch is an error, not an empty preview with Truncated false.
type Patch struct {
	Preview   string
	Lines     int
	Truncated bool
	Err       string
}

// Materialize builds one unified diff from the hunks of one path. budget is
// the max added+deleted lines. Overflow keeps a prefix of whole hunks.
func Materialize(f forge.FileDiff, budget int) Patch {
	if f.Patch == "" {
		return Patch{Err: "missing patch"}
	}
	hunks, err := unidiff.ParseHunks(f.Patch, maxPatchBytes)
	if err != nil {
		return Patch{Err: err.Error()}
	}
	var b strings.Builder
	writePatchHeader(&b, f)
	lines := 0
	truncated := false
	for _, h := range hunks {
		n := changeLines(h)
		if budget > 0 && lines+n > budget && lines > 0 {
			truncated = true
			break
		}
		writeHunk(&b, h)
		lines += n
		if budget > 0 && lines > budget {
			truncated = true
			break
		}
	}
	return Patch{Preview: b.String(), Lines: lines, Truncated: truncated}
}

func changeLines(h unidiff.Hunk) int {
	n := 0
	for _, line := range h.Lines {
		if line.Kind == '+' || line.Kind == '-' {
			n++
		}
	}
	return n
}

func writeHunk(b *strings.Builder, h unidiff.Hunk) {
	fmt.Fprintf(b, "@@ -%d,%d +%d,%d @@\n", h.OldStart, h.OldCount, h.NewStart, h.NewCount)
	for _, line := range h.Lines {
		b.WriteByte(line.Kind)
		b.WriteString(line.Text)
		b.WriteByte('\n')
		if line.NoNewline {
			b.WriteString("\\ No newline at end of file\n")
		}
	}
}

// PatchPayload renders f as a patch `git apply` accepts: git headers for the
// file's add, delete, rename or modify status, then the selected hunks.
// Hunks are numbered from 1 as in Reference.Hunk; a nil set selects every
// hunk. It returns "" when the forge sent no patch, the patch does not parse,
// or no hunk is selected. New and deleted files are written with mode 100644
// because the forge diff does not carry modes.
func PatchPayload(f forge.FileDiff, hunks map[int]bool) string {
	if f.Patch == "" {
		return ""
	}
	parsed, err := unidiff.ParseHunks(f.Patch, maxPatchBytes)
	if err != nil {
		return ""
	}
	var body strings.Builder
	for i, h := range parsed {
		if hunks == nil || hunks[i+1] {
			writeHunk(&body, h)
		}
	}
	if body.Len() == 0 {
		return ""
	}
	var b strings.Builder
	writePatchHeader(&b, f)
	b.WriteString(body.String())
	return b.String()
}

func writePatchHeader(b *strings.Builder, f forge.FileDiff) {
	oldPath, newPath := f.Path, f.Path
	if f.Status == "renamed" && f.PreviousPath != "" {
		oldPath = f.PreviousPath
	}
	fmt.Fprintf(b, "diff --git a/%s b/%s\n", oldPath, newPath)
	switch f.Status {
	case "added":
		fmt.Fprintf(b, "new file mode 100644\n--- /dev/null\n+++ b/%s\n", newPath)
	case "removed", "deleted":
		fmt.Fprintf(b, "deleted file mode 100644\n--- a/%s\n+++ /dev/null\n", oldPath)
	default:
		if oldPath != newPath {
			fmt.Fprintf(b, "rename from %s\nrename to %s\n", oldPath, newPath)
		}
		fmt.Fprintf(b, "--- a/%s\n+++ b/%s\n", oldPath, newPath)
	}
}
