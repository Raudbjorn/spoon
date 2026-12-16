package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// The experiment accepts only independent ranges from the same upstream.
type signature struct {
	anchors map[string]bool
	edits   map[string]bool
}

var term = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]{3,}`)

func signatures(patch []byte) ([]signature, error) {
	files, err := unidiff.Parse(bytes.NewReader(patch), 64<<10)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no diff files")
	}
	result := atlas.Slice(files)
	if len(result.Unknown) > 0 {
		return nil, fmt.Errorf("incomplete comparison: %v", result.Unknown)
	}
	parsed := map[string][]unidiff.Hunk{}
	for _, f := range files {
		if _, exists := parsed[f.Path]; exists {
			return nil, fmt.Errorf("duplicate path %q", f.Path)
		}
		h, err := unidiff.ParseHunks(f.Patch, 64<<10)
		if err != nil {
			return nil, err
		}
		parsed[f.Path] = h
	}
	var out []signature
	for _, u := range result.Units {
		s := signature{map[string]bool{}, map[string]bool{}}
		for _, ref := range u.Hunks {
			if ref.Anchor != "" {
				name := ref.PreviousPath
				if name == "" {
					name = ref.Path
				}
				s.anchors[name+"#"+ref.Anchor] = true
			}
			h := parsed[ref.Path][ref.Hunk-1]
			for _, line := range h.Lines {
				if line.Kind != '+' && line.Kind != '-' {
					continue
				}
				for _, word := range term.FindAllString(line.Text, -1) {
					switch word {
					case "func", "return", "const", "string", "true", "false", "type", "import", "export", "function", "public", "error", "null", "from", "else", "this":
						continue
					}
					s.edits[string(line.Kind)+word] = true
				}
			}
		}
		out = append(out, s)
	}
	return out, nil
}

type match struct {
	Left, Right    int
	Anchor         string
	Same, Opposite int
	Similarity     float64
}

func (m match) candidate() bool { return m.Same >= 2 && m.Similarity >= 0.2 && m.Same > m.Opposite }

// Emit the shared anchor and both unit numbers even for rejected pairs.
func compare(left, right []signature) []match {
	var out []match
	for i, a := range left {
		for j, b := range right {
			m := match{Left: i + 1, Right: j + 1}
			for key := range a.anchors {
				if b.anchors[key] && (m.Anchor == "" || key < m.Anchor) {
					m.Anchor = key
				}
			}
			if m.Anchor == "" {
				continue
			}
			for edit := range a.edits {
				if b.edits[edit] {
					m.Same++
				}
				reverse := "-"
				if strings.HasPrefix(edit, "-") {
					reverse = "+"
				}
				if b.edits[reverse+edit[1:]] {
					m.Opposite++
				}
			}
			if union := len(a.edits) + len(b.edits) - m.Same; union > 0 {
				m.Similarity = float64(m.Same) / float64(union)
			}
			out = append(out, m)
		}
	}
	return out
}
