package atlas

import (
	"fmt"
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// maxPatchPayloadBytes bounds one rendered unit patch payload so a single
// atlas.v2 ledger JSON line stays well under MaxLedgerLineBytes even after
// worst-case JSON string escaping.
const maxPatchPayloadBytes = 8 << 20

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
	hunks, err := unidiff.ParseHunks(f.Patch, maxPatchPayloadBytes)
	if err != nil {
		return Patch{Err: err.Error()}
	}
	var b strings.Builder
	writePatchHeader(&b, f, hunks)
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
// no hunk is selected, or the rendered payload exceeds maxPatchPayloadBytes.
// New and deleted files are written with mode 100644 because the forge diff
// does not carry modes.
func PatchPayload(f forge.FileDiff, hunks map[int]bool) string {
	if f.Patch == "" {
		return ""
	}
	parsed, err := unidiff.ParseHunks(f.Patch, maxPatchPayloadBytes)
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
	writePatchHeader(&b, f, parsed)
	b.WriteString(body.String())
	if b.Len() > maxPatchPayloadBytes {
		return ""
	}
	return b.String()
}

func resolvePatchStatus(f forge.FileDiff, parsed []unidiff.Hunk) string {
	if f.Status != "" {
		return f.Status
	}
	if f.PreviousPath != "" && f.PreviousPath != f.Path {
		return "renamed"
	}
	if len(parsed) == 1 {
		if parsed[0].OldStart == 0 && parsed[0].OldCount == 0 {
			return "added"
		}
		if parsed[0].NewStart == 0 && parsed[0].NewCount == 0 {
			return "deleted"
		}
	}
	return "modified"
}

func writePatchHeader(b *strings.Builder, f forge.FileDiff, parsed []unidiff.Hunk) {
	status := resolvePatchStatus(f, parsed)
	oldPath, newPath := f.Path, f.Path
	if (status == "renamed" || (f.PreviousPath != "" && f.PreviousPath != f.Path)) && f.PreviousPath != "" {
		oldPath = f.PreviousPath
	}
	aPath := quoteGitPath("a/" + oldPath)
	bPath := quoteGitPath("b/" + newPath)
	fmt.Fprintf(b, "diff --git %s %s\n", aPath, bPath)
	switch status {
	case "added":
		fmt.Fprintf(b, "new file mode 100644\n--- /dev/null\n+++ %s\n", bPath)
	case "removed", "deleted":
		fmt.Fprintf(b, "deleted file mode 100644\n--- %s\n+++ /dev/null\n", aPath)
	default:
		if oldPath != newPath {
			fmt.Fprintf(b, "rename from %s\nrename to %s\n", quoteGitPath(oldPath), quoteGitPath(newPath))
		}
		fmt.Fprintf(b, "--- %s\n+++ %s\n", aPath, bPath)
	}
}

// quoteGitPath applies Git's C-style quoting when a path contains quotes,
// backslashes, control characters, non-ASCII bytes, or trailing whitespace.
func quoteGitPath(p string) string {
	needsQuote := strings.HasSuffix(p, " ")
	for i := 0; i < len(p) && !needsQuote; i++ {
		c := p[i]
		if c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			needsQuote = true
		}
	}
	if !needsQuote {
		return p
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\a':
			b.WriteString(`\a`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\v':
			b.WriteString(`\v`)
		default:
			if c < 0x20 || c >= 0x7f {
				fmt.Fprintf(&b, `\%03o`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
