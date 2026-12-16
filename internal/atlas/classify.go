// Package atlas analyzes individual changes without altering fork scores.
package atlas

import (
	"bytes"
	"go/scanner"
	"go/token"
	"path"
	"strings"
	"unicode"

	"github.com/svnbjrn/spoon/internal/heat"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// Classification annotates the evidence. No kind implies that a hunk can be discarded.
type Classification struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// ClassifyHunk keeps tests, documentation and CI distinguishable from noise
// candidates because even a workflow edit can change observable behavior.
func ClassifyHunk(filename string, h unidiff.Hunk) Classification {
	var old, next bytes.Buffer
	changed := false
	for _, line := range h.Lines {
		if line.Kind == '+' || line.Kind == '-' {
			changed = true
		}
		if line.Kind != '+' {
			old.WriteString(line.Text)
			old.WriteByte('\n')
		}
		if line.Kind != '-' {
			next.WriteString(line.Text)
			next.WriteByte('\n')
		}
	}
	if filename == "" || !changed {
		return Classification{"unknown", "Missing path or changed rows"}
	}

	name := strings.ToLower(filename)
	base := path.Base(name)
	stem := strings.TrimSuffix(base, path.Ext(base))
	dir := "/" + path.Dir(name) + "/"
	category := heat.ClassifyFile(name)
	switch {
	case strings.Contains(dir, "/vendor/"), strings.Contains(dir, "/node_modules/"),
		strings.Contains(dir, "/third_party/"), strings.Contains(dir, "/external/"):
		return Classification{"vendored", "Dependency directory"}
	case strings.HasSuffix(base, ".lock"), base == "go.sum", base == "package-lock.json", base == "pnpm-lock.yaml":
		return Classification{"lockfile", "Dependency lock or checksum file"}
	case path.Ext(base) == ".go" && (generatedHeader(h.OldStart, old.Bytes()) || generatedHeader(h.NewStart, next.Bytes())):
		return Classification{"generated", "Go generated-code marker in a file header"}
	case category == heat.FileCategoryGenerated, category == heat.FileCategoryJunk:
		return Classification{"generated", "Generated, minified or build output path"}
	case strings.HasPrefix(name, ".github/workflows/"), name == ".gitlab-ci.yml", strings.HasPrefix(name, ".circleci/"):
		return Classification{"ci", "CI workflow edit may change build or test behavior"}
	case strings.Contains(dir, "/tests/"), strings.Contains(dir, "/test/"), strings.Contains(dir, "/__tests__/"),
		strings.HasSuffix(base, "_test.go"), strings.HasSuffix(base, "_test.py"),
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"),
		strings.HasSuffix(stem, ".test"), strings.HasSuffix(stem, ".spec"):
		return Classification{"test", "Test file or directory"}
	case strings.HasPrefix(name, "docs/"), strings.HasPrefix(name, "doc/"), base == "readme":
		return Classification{"docs", "Documentation path"}
	case category == heat.FileCategoryDocsConf:
		if heat.ClassifyFile(base) == heat.FileCategoryDocsConf && !strings.HasPrefix(base, ".") {
			return Classification{"docs", "Documentation extension"}
		}
		return Classification{"unknown", "Configuration edit with uncertain impact"}
	}

	if compact(old.String()) == compact(next.String()) {
		if path.Ext(base) != ".go" {
			return Classification{"unknown", "Whitespace may affect behavior in this format"}
		}
		if h.OldStart != 1 || h.NewStart != 1 {
			return Classification{"unknown", "Earlier Go lines may open a raw string"}
		}
		return classifyGoWhitespace(old.Bytes(), next.Bytes())
	}
	return Classification{"source", "Changed source rows"}
}

// A diff may end before the package clause, or start inside a raw string.
func generatedHeader(start int, src []byte) bool {
	if start != 1 {
		return false
	}
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(src))
	scan.Init(file, src, func(token.Position, string) {}, scanner.ScanComments)
	for {
		pos, tok, text := scan.Scan()
		if tok != token.COMMENT || scan.ErrorCount != 0 {
			return false
		}
		if file.PositionFor(pos, false).Column == 1 && strings.HasPrefix(text, "// Code generated ") && strings.HasSuffix(text, " DO NOT EDIT.") {
			return true
		}
	}
}

func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// Keep literal contents, token boundaries and inserted semicolons significant.
// Equal comment tokens alone cannot prove that a cgo preamble is still
// attached to import "C" or that a build directive is still active.
func classifyGoWhitespace(old, next []byte) Classification {
	var a, b scanner.Scanner
	hasComment := false
	files := token.NewFileSet()
	ignore := func(token.Position, string) {}
	a.Init(files.AddFile("", -1, len(old)), old, ignore, scanner.ScanComments)
	b.Init(files.AddFile("", -1, len(next)), next, ignore, scanner.ScanComments)
	for {
		_, x, left := a.Scan()
		_, y, right := b.Scan()
		if a.ErrorCount != 0 || b.ErrorCount != 0 || x != y || left != right {
			return Classification{"source", "Go tokens differ or could not be verified"}
		}
		if x == token.COMMENT {
			hasComment = true
		}
		if x == token.EOF {
			if hasComment {
				return Classification{"unknown", "Whitespace may affect Go comments or directives"}
			}
			return Classification{"formatting", "Only whitespace differs and Go tokens match within the hunk"}
		}
	}
}
