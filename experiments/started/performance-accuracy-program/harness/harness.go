// Package harness is the W0.1 run-manifest writer. It binds the schema
// validator (manifest.Validate), opaque identity helpers (identity
// package), and a deterministic JSON encoder so two repeated runs with
// the same inputs emit byte-identical deterministic output.
//
// W0.1 collection seam:
//
//	HashFixture(path)              SHA-256 of a real file
//	HashArtifactBytes(name, b)     SHA-256 of an in-memory artifact
//	ScoreFixture(...)              deterministic fixture scorer
//	Render(inputs, measurements)   assemble + validate Manifest
package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	Tokenizer        manifest.TokenizerRecord
	Runtime          manifest.RuntimeRecord
	FrozenInputs     manifest.FrozenInputs
	GitHubTransport  manifest.GitHubTransport
	RankedCandidates []RankedCandidate
}

// RankedCandidate mirrors manifest.RankedCandidate. Defined here so
// callers can build the run envelope without importing manifest
// directly.
type RankedCandidate struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	Tier  int     `json:"tier"`
}

// HashFixture reads a real file from disk and returns its SHA-256
// (64-char lowercase hex). This is the binding collection seam for
// the W0.1 acceptance test: the determinism proof must read the
// actual fixture bytes, not compare duplicated placeholder strings.
func HashFixture(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("HashFixture: %s: %w", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("HashFixture: %s: copy: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// HashArtifactBytes returns the SHA-256 of an in-memory artifact.
func HashArtifactBytes(name string, b []byte) string {
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// ScoreFunc is a deterministic fixture scorer. It receives the
// fixture bytes and a candidate identifier and returns the candidate's
// score. Implementations must be deterministic: same bytes + same id
// => same score. They must NOT touch the filesystem, network, or
// wall-clock.
type ScoreFunc func(candidateID string, fixture []byte) (score float64, tier int, err error)

// ScoreFixtures runs the deterministic scorer across every frozen
// candidate, returning the corresponding manifest rows. The fixture
// bytes are loaded once from disk; the scorer is called once per
// candidate in the order specified by FrozenInputs.CandidateOrder.
//
// Errors are classified:
//
//   - err is nil => ranked row with the returned score/tier.
//   - err is non-nil => FailureRow carrying the error message.
//   - the candidate is in MissingIDs (caller pre-classified) =>
//     MissingRow.
//
// The scorer is the binding determinism boundary: identical fixture
// bytes and identical candidate IDs must produce identical ranked
// rows across runs.
func ScoreFixtures(fixturePath string, candidateOrder []string, missingIDs []string, scorer ScoreFunc) (ranked []RankedCandidate, failures []manifest.FailureRow, missing []manifest.MissingRow, err error) {
	fixtureBytes, err := os.ReadFile(fixturePath)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("ScoreFixtures: read %s: %w", fixturePath, err)
	}
	missingSet := make(map[string]bool, len(missingIDs))
	for _, id := range missingIDs {
		missingSet[id] = true
	}
	for _, id := range candidateOrder {
		if missingSet[id] {
			missing = append(missing, manifest.MissingRow{CandidateID: id, Reason: "pre-classified missing"})
			continue
		}
		score, tier, scoreErr := scorer(id, fixtureBytes)
		if scoreErr != nil {
			failures = append(failures, manifest.FailureRow{
				CandidateID: id,
				Kind:        "scorer_error",
				Detail:      scoreErr.Error(),
				Tier:        0,
			})
			continue
		}
		ranked = append(ranked, RankedCandidate{ID: id, Score: score, Tier: tier})
	}
	return ranked, failures, missing, nil
}

// Render assembles a Manifest from Inputs and the nondeterministic
// Measurements, sorts every collection into canonical order, validates
// the result, and returns it.
func Render(in Inputs, measurements manifest.Measurements) (manifest.Manifest, error) {
	if in.GitHubTransport.AuthClass == "opaque" && in.GitHubTransport.AuthOpaqueID == "" {
		return manifest.Manifest{}, errors.New("harness: authClass=opaque requires a non-empty authOpaqueId")
	}
	if in.GitHubTransport.AuthOpaqueID != "" {
		if err := identity.MustNotContainAuthMaterial("githubTransport.authOpaqueId", in.GitHubTransport.AuthOpaqueID); err != nil {
			return manifest.Manifest{}, err
		}
	}
	// Sort ranked candidates by score desc, then id asc.
	ranked := append([]RankedCandidate(nil), in.RankedCandidates...)
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Score != ranked[j].Score {
			return ranked[i].Score > ranked[j].Score
		}
		return ranked[i].ID < ranked[j].ID
	})

	coverage := measurements.Coverage
	manifest.SortFailedRows(coverage.FailureRows)
	manifest.SortMissingRows(coverage.MissingRows)
	// The top-level FailedRows mirror is constructed from BOTH the
	// failure ledger and the missing ledger. The validator compares
	// IDs, not counts.
	failedRows := buildTopLevelFailedRows(coverage.FailureRows, coverage.MissingRows)
	manifest.SortFailedRows(failedRows)

	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Provenance: manifest.ProvenanceDirtySorted(manifest.Provenance{
			ResearchSHA: in.ResearchSHA, GitHEAD: in.GitHEAD, DirtyPaths: in.DirtyPaths,
			GoVersion: in.GoVersion, ModuleVersions: in.ModuleVersions,
		}),
		Model:           in.Model,
		Tokenizer:       in.Tokenizer,
		Runtime:         in.Runtime,
		FrozenInputs:    in.FrozenInputs,
		GitHubTransport: in.GitHubTransport,
		Measurements: manifest.Measurements{
			WallTimeMS:            measurements.WallTimeMS,
			P50MS:                 measurements.P50MS,
			P95MS:                 measurements.P95MS,
			PeakRSSMiB:            measurements.PeakRSSMiB,
			PeakVRAMMiB:           measurements.PeakVRAMMiB,
			ArtifactDownloadBytes: measurements.ArtifactDownloadBytes,
			Coverage:              coverage,
		},
		FailedRows:       failedRows,
		RankedCandidates: toManifestCandidates(ranked),
	}
	if err := manifest.Validate(m); err != nil {
		return manifest.Manifest{}, err
	}
	return m, nil
}

func buildTopLevelFailedRows(failures []manifest.FailureRow, missing []manifest.MissingRow) []manifest.FailureRow {
	out := make([]manifest.FailureRow, 0, len(failures)+len(missing))
	for _, f := range failures {
		out = append(out, f)
	}
	for _, mi := range missing {
		out = append(out, manifest.FailureRow{
			CandidateID: mi.CandidateID,
			Kind:        "missing",
			Detail:      mi.Reason,
			Tier:        0,
		})
	}
	return out
}

func toManifestCandidates(in []RankedCandidate) []manifest.RankedCandidate {
	out := make([]manifest.RankedCandidate, len(in))
	for i, r := range in {
		out[i] = manifest.RankedCandidate{ID: r.ID, Score: r.Score, Tier: r.Tier}
	}
	return out
}

// MarshalCanonical emits the manifest as a single line of JSON.
func MarshalCanonical(m manifest.Manifest) (string, error) {
	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return "", fmt.Errorf("marshal: %w", err)
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return string(out), nil
}

// DeterministicHash re-exports manifest.DeterministicHash and surfaces
// the error rather than swallowing it.
func DeterministicHash(m manifest.Manifest) (string, error) {
	return manifest.DeterministicHash(m)
}

// Write renders the manifest and writes it atomically to <dir>/<name>.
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

// ReadFile is exported for tests that need to read the written file.
func ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
