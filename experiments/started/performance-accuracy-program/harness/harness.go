// Package harness is the W0.1 run-manifest writer. It binds the schema
// validator (manifest.Validate), opaque identity helpers (identity
// package), and a deterministic JSON encoder so two repeated runs with
// the same inputs emit byte-identical deterministic output.
//
// The harness is intentionally side-effect-free at the import level:
// every function returns a value or an error. File I/O lives behind
// Write, which writes atomically (temp file + rename) so an
// interrupted run cannot leave a half-written manifest on disk.
package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/svnbjrn/spoon/experiments/started/performance-accuracy-program/identity"
	"github.com/svnbjrn/spoon/experiments/started/performance-accuracy-program/manifest"
)

// Inputs are the deterministic inputs to one run. Measurements are
// passed separately because they are explicitly nondeterministic.
type Inputs struct {
	ResearchSHA      string
	GitHEAD          string
	DirtyPaths       []string
	GoVersion        string
	ModuleVersions   map[string]string
	Model            manifest.ModelRecord
	Runtime          manifest.RuntimeRecord
	FrozenInputs     manifest.FrozenInputs
	GitHubTransport  manifest.GitHubTransport
	RankedCandidates []RankedCandidate
}

// RankedCandidate is one row of the experiment's deterministic output.
// Score is the canonical ranking metric; Tier is an optional
// coarse-grained band (1..3) carried through for downstream heat code.
type RankedCandidate struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	Tier  int     `json:"tier"`
}

// Render assembles a Manifest from deterministic Inputs and the
// nondeterministic Measurements slice, sorts every collection into a
// canonical order, validates the result, and returns it. Two calls with
// identical inputs and identical measurements produce byte-identical
// JSON (see MarshalCanonical).
func Render(in Inputs, measurements manifest.Measurements) (manifest.Manifest, error) {
	if in.GitHubTransport.AuthClass == "opaque" && in.GitHubTransport.AuthOpaqueID == "" {
		return manifest.Manifest{}, fmt.Errorf("harness: authClass=opaque requires a non-empty authOpaqueId")
	}
	if in.GitHubTransport.AuthOpaqueID != "" {
		if err := identity.MustNotContainAuthMaterial("githubTransport.authOpaqueId", in.GitHubTransport.AuthOpaqueID); err != nil {
			return manifest.Manifest{}, err
		}
	}
	// Sort ranked candidates deterministically: score desc, then id asc.
	ranked := append([]RankedCandidate(nil), in.RankedCandidates...)
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Score != ranked[j].Score {
			return ranked[i].Score > ranked[j].Score
		}
		return ranked[i].ID < ranked[j].ID
	})

	m := manifest.Manifest{
		SchemaVersion:    manifest.SchemaVersion,
		Provenance:       manifest.ProvenanceDirtySorted(manifest.Provenance(in.p())),
		Model:            in.Model,
		Runtime:          in.Runtime,
		FrozenInputs:     in.FrozenInputs,
		GitHubTransport:  in.GitHubTransport,
		Measurements:     measurements,
		FailedRows:       append([]manifest.FailureRow(nil), measurements.Coverage.FailureRows...),
		RankedCandidates: toManifestCandidates(ranked),
	}
	// Sort the top-level FailedRows into canonical order so the JSON
	// encoding is byte-stable across runs.
	manifest.SortFailedRows(m.FailedRows)
	manifest.SortMissingRows(m.Measurements.Coverage.MissingRows)
	if err := manifest.Validate(m); err != nil {
		return manifest.Manifest{}, err
	}
	return m, nil
}

// helper: convert harness.RankedCandidate to manifest.RankedCandidate so
// the schema's encoding tags apply.
func toManifestCandidates(in []RankedCandidate) []manifest.RankedCandidate {
	out := make([]manifest.RankedCandidate, len(in))
	for i, r := range in {
		out[i] = manifest.RankedCandidate{ID: r.ID, Score: r.Score, Tier: r.Tier}
	}
	return out
}

// MarshalCanonical emits the manifest as a single line of JSON with
// sorted map keys. Two renders with equal inputs always produce equal
// bytes.
func MarshalCanonical(m manifest.Manifest) (string, error) {
	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return "", fmt.Errorf("marshal: %w", err)
	}
	// Encoder always appends a trailing newline; strip it.
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return string(out), nil
}

// DeterministicHash is a re-export of manifest.DeterministicHash for
// callers who want a single import path.
func DeterministicHash(m manifest.Manifest) string {
	return manifest.DeterministicHash(m)
}

// Write renders the manifest and writes it atomically to <dir>/<name>.
// Returns the final on-disk path.
func Write(dir, name string, in Inputs, measurements manifest.Measurements) (string, error) {
	m, err := Render(in, measurements)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", dir, err)
	}
	final := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, name+".tmp.*")
	if err != nil {
		return "", fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()
	enc := json.NewEncoder(tmp)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "")
	if err := enc.Encode(m); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("encode: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("close: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("chmod: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("rename: %w", err)
	}
	return final, nil
}

// readAll is exported for tests only.
func readAll(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// InputsToProvenance converts the harness's Inputs into a
// manifest.Provenance, applying canonical sorting for the DirtyPaths
// slice.
func (in Inputs) p() provenanceRaw {
	return provenanceRaw{
		ResearchSHA:    in.ResearchSHA,
		GitHEAD:        in.GitHEAD,
		DirtyPaths:     in.DirtyPaths,
		GoVersion:      in.GoVersion,
		ModuleVersions: in.ModuleVersions,
	}
}

// provenanceRaw is the input-side view of Provenance. It exists so the
// Render path can apply the canonical sort before the type becomes a
// manifest.Provenance.
type provenanceRaw struct {
	ResearchSHA    string
	GitHEAD        string
	DirtyPaths     []string
	GoVersion      string
	ModuleVersions map[string]string
}
