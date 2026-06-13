package pattern

import (
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
)

// Digest size caps. The encoder truncates around 512 tokens anyway, so a
// digest much longer than this only pushes the discriminative material past
// the truncation point.
const (
	DefaultDigestMaxChars = 1800
	defaultDeltaMaxChars  = 700
	maxFilesPerCommitLine = 6
)

// ReadmeDelta returns the lines present in the fork's README but absent from
// the upstream's, in fork order — the fork's *own words* about what it
// changed, which is the closest natural-language match to the force-pair
// anchors. Most forks leave the README untouched; for them this is empty,
// which is itself signal. Badge/image-only lines are skipped; output is
// capped at maxChars (defaultDeltaMaxChars when <= 0).
func ReadmeDelta(upstream, fork string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = defaultDeltaMaxChars
	}
	if strings.TrimSpace(fork) == "" {
		return ""
	}
	base := make(map[string]struct{})
	for _, line := range strings.Split(upstream, "\n") {
		base[normalizeReadmeLine(line)] = struct{}{}
	}
	var b strings.Builder
	for _, line := range strings.Split(fork, "\n") {
		norm := normalizeReadmeLine(line)
		if norm == "" || len(norm) < 4 {
			continue
		}
		if strings.HasPrefix(norm, "![") || strings.HasPrefix(norm, "[![") {
			continue // badges and images carry no prose signal
		}
		if _, ok := base[norm]; ok {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if b.Len()+len(trimmed)+1 > maxChars {
			break
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(trimmed)
	}
	return b.String()
}

func normalizeReadmeLine(line string) string {
	return strings.Join(strings.Fields(strings.ToLower(line)), " ")
}

// BuildDigest composes the force-pair classification digest, most
// discriminative material first:
//
//  1. the README delta (the fork's stated intent, in prose),
//  2. commit subjects, each paired with the files it touched when
//     per-commit files were fetched ("fix race in refresh :: auth/token.go"),
//  3. the remaining touched-path list.
//
// Merge commits and duplicate subjects are dropped. Output is capped at
// maxChars (DefaultDigestMaxChars when <= 0).
func BuildDigest(commits []forge.AheadCommit, paths, readmeDelta string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = DefaultDigestMaxChars
	}
	var b strings.Builder
	if readmeDelta != "" {
		b.WriteString(readmeDelta)
	}

	seen := make(map[string]struct{}, len(commits))
	for _, c := range commits {
		msg := firstLine(c.Message)
		if msg == "" || strings.HasPrefix(strings.ToLower(msg), "merge") {
			continue
		}
		key := strings.ToLower(msg)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		line := msg
		if len(c.Files) > 0 {
			fileNames := make([]string, 0, maxFilesPerCommitLine)
			for _, f := range c.Files {
				if f.Path == "" {
					continue
				}
				fileNames = append(fileNames, f.Path)
				if len(fileNames) == maxFilesPerCommitLine {
					break
				}
			}
			if len(fileNames) > 0 {
				line += " :: " + strings.Join(fileNames, " ")
			}
		}
		if b.Len()+len(line)+1 > maxChars {
			return b.String()
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}

	if paths != "" && b.Len() < maxChars {
		remaining := maxChars - b.Len() - 1
		if remaining > 0 {
			if len(paths) > remaining {
				paths = paths[:remaining]
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(paths)
		}
	}
	return b.String()
}
