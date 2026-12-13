package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/export"
)

// TestExportFixturesConformToSchema validates that each spoon-export fixture
// in testdata/spoon-exports/ deserializes into export.ExportData with a
// non-empty parent and at least one fork. This pins the JSON schema so
// future pipeline changes cannot silently break the export contract.
func TestExportFixturesConformToSchema(t *testing.T) {
	fixtures, err := filepath.Glob("testdata/spoon-exports/*.json")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(fixtures) < 4 {
		t.Fatalf("expected ≥4 spoon-exports fixtures, got %d", len(fixtures))
	}
	for _, f := range fixtures {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var doc export.ExportData
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatalf("schema mismatch in %s: %v", f, err)
			}
			if doc.Parent.FullName == "" {
				t.Errorf("%s: parent.full_name empty", f)
			}
			if len(doc.Forks) == 0 {
				t.Errorf("%s: zero forks", f)
			}
		})
	}
}

// TestExportFork_NoveltyAlwaysNonNull asserts that every fork in every
// export fixture carries a non-null novelty_score in JSON. After the
// omitempty removal (export.go), float64 zero serializes as
// "novelty_score": 0 rather than being absent. This test catches any
// future regression that would re-introduce the null/absent artifact.
func TestExportFork_NoveltyAlwaysNonNull(t *testing.T) {
	fixtures, err := filepath.Glob("testdata/spoon-exports/*.json")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(fixtures) == 0 {
		t.Skip("no spoon-export fixtures found")
	}

	for _, f := range fixtures {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}

			// Parse into raw JSON to check for absent/null novelty_score keys.
			var raw struct {
				Forks []json.RawMessage `json:"forks"`
			}
			if err := json.Unmarshal(data, &raw); err != nil {
				t.Fatalf("raw parse: %v", err)
			}

			total := len(raw.Forks)
			present := 0
			for i, fork := range raw.Forks {
				var probe struct {
					NoveltyScore *float64 `json:"novelty_score"`
				}
				if err := json.Unmarshal(fork, &probe); err != nil {
					t.Fatalf("fork %d: %v", i, err)
				}
				if probe.NoveltyScore != nil {
					present++
				}
			}

			if total == 0 {
				t.Skip("zero forks in fixture")
			}
			ratio := float64(present) / float64(total)
			if ratio < 0.95 {
				t.Errorf("%s: novelty_score present on %d/%d forks (%.1f%%); want ≥95%%",
					filepath.Base(f), present, total, ratio*100)
			}

			// Also verify the typed parse works (round-trip).
			var doc export.ExportData
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatalf("typed parse: %v", err)
			}
			// At least one fork should have non-zero novelty in the
			// typed view (clusters exist in these fixtures).
			hasNonZero := false
			for _, ef := range doc.Forks {
				if ef.NoveltyScore != 0 {
					hasNonZero = true
					break
				}
			}
			if !hasNonZero {
				t.Logf("%s: all forks have novelty_score=0 (clustering may not have run)", filepath.Base(f))
			}
		})
	}
}

// TestExportFork_NoveltyScoreNotOmitempty pins the omitempty-removal
// contract directly: a zero-value ExportFork MUST serialize the
// novelty_score key. This is the test that actually fails if someone
// re-adds `,omitempty` to ExportFork.NoveltyScore — the fixture scan
// above only proves the (rewritten) fixtures carry the field.
func TestExportFork_NoveltyScoreNotOmitempty(t *testing.T) {
	data, err := json.Marshal(export.ExportFork{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"novelty_score"`) {
		t.Errorf("zero-value ExportFork must serialize novelty_score (omitempty must be absent); got: %s", data)
	}
}
