package atlas

import (
	"path"
	"strings"
)

// Evidence is what a path list says about a fork. It does not read GitHub.
type Evidence struct {
	HasTests bool
	HasDocs  bool
	HasBench bool
}

// ScanEvidence classifies paths. A test file, a markdown note, and a bench
// artifact each set one flag.
func ScanEvidence(paths []string) Evidence {
	var ev Evidence
	for _, p := range paths {
		base := strings.ToLower(path.Base(p))
		switch {
		case strings.Contains(base, "_test.") || strings.HasPrefix(base, "test-") || strings.Contains(p, "/tests/"):
			ev.HasTests = true
		case strings.HasSuffix(base, ".md"):
			ev.HasDocs = true
		case strings.HasPrefix(base, "bench-") || strings.Contains(base, "kld_summary"):
			ev.HasBench = true
		}
	}
	return ev
}
