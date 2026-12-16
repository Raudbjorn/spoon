package pattern

import (
	"strings"
	"unicode/utf8"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

const (
	maxDigestBytes    = 1800
	maxReadmeBytes    = 700
	maxPatchBytes     = 64 << 10
	maxFilesPerCommit = 6
)

// Use only README additions from the compared branch. Fetching default-branch
// READMEs can describe an entirely different change.
func readmeDelta(diffs []forge.FileDiff) (string, string) {
	for i := range diffs {
		d := &diffs[i]
		name := strings.ToLower(d.Path)
		if name != "readme" && (!strings.HasPrefix(name, "readme.") || strings.Contains(name, "/")) {
			continue
		}
		hunks, err := unidiff.ParseHunks(d.Patch, maxPatchBytes)
		if err != nil {
			return "", "README delta unavailable (" + err.Error() + ")"
		}
		var b strings.Builder
		added, removed := 0, 0
		for _, h := range hunks {
			for _, l := range h.Lines {
				switch l.Kind {
				case '-':
					removed++
				case '+':
					added++
					line := strings.TrimSpace(l.Text)
					if len(line) < 4 || strings.HasPrefix(line, "![") || strings.HasPrefix(line, "[![") {
						continue
					}
					if b.Len()+len(line)+1 <= maxReadmeBytes {
						b.WriteString(line)
						b.WriteByte('\n')
					}
				}
			}
		}
		if (d.Additions != 0 || d.Deletions != 0) && (added != d.Additions || removed != d.Deletions) {
			return "", "README patch counts disagree with file statistics"
		}
		return strings.TrimSpace(b.String()), ""
	}
	return "", ""
}

// BuildDigest prioritizes README additions, distinct non-merge subjects
// with their available files, then the compared paths. Returns any README gap.
func BuildDigest(t2 *forge.T2Data) (string, string) {
	var b strings.Builder
	write := func(line string) {
		remaining := maxDigestBytes - b.Len()
		if remaining <= 1 || line == "" {
			return
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
			remaining--
		}
		if len(line) > remaining {
			for remaining > 0 && !utf8.RuneStart(line[remaining]) {
				remaining--
			}
			line = line[:remaining]
		}
		b.WriteString(line)
	}
	delta, gap := readmeDelta(t2.Diffs)
	write(delta)
	seen := make(map[string]bool)
	for i := range t2.Commits {
		c := &t2.Commits[i]
		if b.Len() >= maxDigestBytes-1 {
			break
		}
		msg := firstLine(c.Message)
		key := strings.ToLower(msg)
		if key == "" || strings.HasPrefix(key, "merge ") || seen[key] {
			continue
		}
		seen[key] = true
		var files []string
		for j := range c.Files {
			if path := c.Files[j].Path; path != "" {
				files = append(files, path)
				if len(files) == maxFilesPerCommit {
					break
				}
			}
		}
		if len(files) > 0 {
			msg += " :: " + strings.Join(files, " ")
		}
		write(msg)
	}
	for i := range t2.Diffs {
		if b.Len() >= maxDigestBytes-1 {
			break
		}
		write(t2.Diffs[i].Path)
	}
	return strings.TrimSpace(b.String()), gap
}
