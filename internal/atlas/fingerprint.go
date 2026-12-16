package atlas

import (
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
)

// Fingerprint is what one slice shows. Dropped is set only for a slice whose
// hunks are all formatting, lockfile, vendored, or generated. CI is not dropped.
type Fingerprint struct {
	Kind              string
	Paths             []string
	UpstreamAnchors   []Anchor
	NewExportsOrFlags []string
	HasTests          *bool
	DepDelta          []string
	Dropped           bool
}

// Fingerprints splits a fork and drops noise slices without touching the rest.
func Fingerprints(files []forge.FileDiff) (kept, dropped []Fingerprint) {
	sliced := Slice(files)
	patch := map[string]string{}
	for _, f := range files {
		patch[f.Path] = f.Patch
	}
	for _, unit := range sliced.Units {
		fp := fingerprint(unit, patch)
		if fp.Dropped {
			dropped = append(dropped, fp)
			continue
		}
		kept = append(kept, fp)
	}
	return kept, dropped
}

func fingerprint(unit Unit, patch map[string]string) Fingerprint {
	fp := Fingerprint{Kind: "unknown"}
	drop := len(unit.Hunks) > 0
	hasTest := false
	seen := map[string]bool{}
	for _, h := range unit.Hunks {
		if !noiseKind(h.Kind) {
			drop = false
		}
		if h.Kind == "source" || h.Kind == "ci" || h.Kind == "test" || h.Kind == "docs" {
			fp.Kind = h.Kind
		}
		if h.Kind == "test" {
			hasTest = true
		}
		if h.Anchor != "" {
			fp.UpstreamAnchors = append(fp.UpstreamAnchors, Anchor{Path: h.Path, Kind: "header", Symbol: h.Anchor})
		}
		if !seen[h.Path] {
			seen[h.Path] = true
			fp.Paths = append(fp.Paths, h.Path)
			if h.Path == "go.mod" {
				fp.DepDelta = requireLines(patch[h.Path])
			}
		}
	}
	if drop || replaceOnly(fp, patch) {
		fp.Dropped = true
		if len(unit.Hunks) > 0 {
			fp.Kind = unit.Hunks[0].Kind
		}
		return fp
	}
	fp.HasTests = &hasTest
	return fp
}

func replaceOnly(fp Fingerprint, patch map[string]string) bool {
	if len(fp.Paths) == 0 {
		return false
	}
	for _, p := range fp.Paths {
		if p != "go.mod" || !strings.Contains(patch[p], "replace ") {
			return false
		}
	}
	return len(fp.DepDelta) == 0
}

func noiseKind(kind string) bool {
	switch kind {
	case "formatting", "lockfile", "vendored", "generated":
		return true
	default:
		return false
	}
}

func requireLines(patch string) []string {
	var out []string
	for line := range strings.Lines(patch) {
		if !strings.HasPrefix(line, "+") {
			continue
		}
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "+"))
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || trimmed == ")" || trimmed == "require (" {
			continue
		}
		if strings.HasPrefix(trimmed, "require ") {
			dep := strings.TrimSpace(strings.TrimPrefix(trimmed, "require "))
			if dep != "" && dep != "(" {
				out = append(out, dep)
			}
			continue
		}
		if strings.HasPrefix(trimmed, "module ") || strings.HasPrefix(trimmed, "go ") || strings.HasPrefix(trimmed, "toolchain ") || strings.HasPrefix(trimmed, "replace ") || strings.HasPrefix(trimmed, "exclude ") || strings.HasPrefix(trimmed, "retract ") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}
