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
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", f.Path, f.Path, f.Path, f.Path)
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
