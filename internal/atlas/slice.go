package atlas

import (
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// Limit the quadratic comparison pass and the amount of evidence retained.
const (
	maxHunks      = 256
	maxPatchBytes = 64 << 10
	maxPatchTotal = 2 << 20
	minWeight     = 4
)

type Reference struct {
	Path         string `json:"path"`
	PreviousPath string `json:"previousPath,omitempty"`
	Hunk         int    `json:"hunk"`
	OldStart     int    `json:"oldStart"`
	NewStart     int    `json:"newStart"`
	OldLines     int    `json:"oldLines,omitempty"`
	NewLines     int    `json:"newLines,omitempty"`
	Anchor       string `json:"anchor,omitempty"`
	Classification
	Weight   int      `json:"weight,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
}

type Unit struct {
	Confidence string      `json:"confidence"`
	Hunks      []Reference `json:"hunks"`
}

type Gap struct {
	Path         string `json:"path,omitempty"`
	Reason       string `json:"reason"`
	SkippedFiles int    `json:"skippedFiles,omitempty"`
	SourceFork   string `json:"source_fork,omitempty"`
	HeadSHA      string `json:"head_sha,omitempty"`
	Stage        string `json:"stage,omitempty"`
	Additions    int    `json:"additions,omitempty"`
	Deletions    int    `json:"deletions,omitempty"`
	PatchBytes   int    `json:"patch_bytes,omitempty"`
	HunkCount    int    `json:"hunk_count,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

type Result struct {
	Units   []Unit `json:"units"`
	Unknown []Gap  `json:"unknown,omitempty"`
}

type node struct {
	ref   Reference
	stem  string
	words map[string]bool
}

var identifier = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]{5,}`)

func describe(f forge.FileDiff, index int, h unidiff.Hunk) node {
	r := Reference{Path: f.Path, PreviousPath: f.PreviousPath, Hunk: index + 1, OldStart: h.OldStart, NewStart: h.NewStart, OldLines: h.OldCount, NewLines: h.NewCount, Classification: ClassifyHunk(f.Path, h)}
	if f.Status != "added" {
		r.Anchor = unidiff.AnchorFor(h)
	}
	base := path.Base(f.Path)
	stem := strings.TrimSuffix(base, path.Ext(base))
	for _, suffix := range []string{"_test", ".test", ".spec"} {
		stem = strings.TrimSuffix(stem, suffix)
	}
	words := make(map[string]bool)
	for _, l := range h.Lines {
		if l.Kind == ' ' {
			continue
		}
		for _, word := range identifier.FindAllString(l.Text, 32) {
			switch word {
			case "return", "import", "export", "function", "string", "public", "default", "assert", "require", "expect":
				continue
			}
			if len(word) <= 80 {
				words[word] = true
			}
		}
		if len(words) >= 64 {
			break
		}
	}
	return node{r, stem, words}
}

func strength(a, b node) (int, []string) {
	if a.ref.Kind != b.ref.Kind {
		for _, kind := range []string{a.ref.Kind, b.ref.Kind} {
			switch kind {
			case "generated", "vendored", "lockfile", "formatting", "unknown":
				return 0, nil
			}
		}
	}
	weight := 0
	var evidence []string
	if a.ref.Path == b.ref.Path {
		weight += 4
		if a.ref.Anchor != "" && b.ref.Anchor != "" && a.ref.Anchor != b.ref.Anchor {
			weight -= 2
		}
		evidence = append(evidence, "same file")
		if a.ref.Anchor != "" && a.ref.Anchor == b.ref.Anchor {
			weight += 3
			evidence = append(evidence, "same declaration")
		}
	} else if a.stem != "" && a.stem == b.stem && (a.ref.Kind == "test") != (b.ref.Kind == "test") {
		weight += 4
		evidence = append(evidence, "matching test stem")
	}
	shared := 0
	for word := range a.words {
		if b.words[word] {
			shared++
			if shared == 3 {
				break
			}
		}
	}
	if shared > 0 {
		weight += shared * 2
		evidence = append(evidence, "shared identifiers")
	}
	return weight, evidence
}

// Slice groups hunks in comparison order. A new hunk must meet the threshold
// against every member, so a single bridge cannot join unrelated groups.
func Slice(files []forge.FileDiff) Result {
	result := Result{Units: []Unit{}}
	var groups [][]node
	size, count := 0, 0
	for i, f := range files {
		if i >= forge.CompareFilesCap || len(f.Patch) > maxPatchTotal-size {
			result.Unknown = append(result.Unknown, Gap{Path: f.Path, Reason: "comparison limit reached", SkippedFiles: len(files) - i})
			break
		}
		size += len(f.Patch)
		hunks, err := unidiff.ParseHunks(f.Patch, maxPatchBytes)
		if err != nil {
			result.Unknown = append(result.Unknown, Gap{Path: f.Path, Reason: err.Error()})
			continue
		}
		if f.Additions != 0 || f.Deletions != 0 {
			added, removed := 0, 0
			for _, h := range hunks {
				for _, line := range h.Lines {
					switch line.Kind {
					case '+':
						added++
					case '-':
						removed++
					}
				}
			}
			if added != f.Additions || removed != f.Deletions {
				result.Unknown = append(result.Unknown, Gap{Path: f.Path, Reason: "patch counts disagree with file statistics"})
				continue
			}
		}
		if count+len(hunks) > maxHunks {
			result.Unknown = append(result.Unknown, Gap{Path: f.Path, Reason: "hunk limit reached", SkippedFiles: len(files) - i})
			break
		}
		count += len(hunks)
		for j, h := range hunks {
			current := describe(f, j, h)
			best, score := -1, minWeight-1
			var evidence []string
			for k, group := range groups {
				minimum := math.MaxInt
				var reason []string
				for _, other := range group {
					w, why := strength(current, other)
					if w < minimum {
						minimum, reason = w, why
					}
					if minimum <= score {
						break
					}
				}
				if minimum > score {
					best, score, evidence = k, minimum, reason
				}
			}
			if best < 0 {
				groups = append(groups, []node{current})
				continue
			}
			current.ref.Weight = score
			current.ref.Evidence = evidence
			groups[best] = append(groups[best], current)
		}
	}
	for _, group := range groups {
		u := Unit{Confidence: "low"}
		for _, n := range group {
			u.Hunks = append(u.Hunks, n.ref)
		}
		if len(group) > 1 && !slices.ContainsFunc(u.Hunks[1:], func(r Reference) bool { return r.Weight < 6 }) {
			u.Confidence = "medium"
		}
		result.Units = append(result.Units, u)
	}
	return result
}
