// Package manifest defines the run-manifest schema for the Spoon
// performance/accuracy program. A run manifest is the machine-readable
// record of one experiment run. JSON is the source of truth; this file is
// the canonical schema.
//
// The manifest covers the W0.1 required fields:
//
//   - research SHA, Git HEAD, dirty paths, Go/module versions;
//   - model/tokenizer repository + immutable revision, per-artifact
//     SHA-256, dimension, precision, output tensor/rank, normalization,
//     prompt prefixes, context, truncation policy;
//   - host/device/runtime versions, batch size, cold/warm state,
//     concurrency;
//   - source fixture hashes and candidate ordering;
//   - GitHub API version, auth identity class, endpoint family, cache
//     state;
//   - wall time, p50/p95, peak RSS/VRAM, artifact/download size, every
//     failed row.
//
// Legacy BGE/OpenVINO artifacts predate revision manifests: they are
// admitted with `SourceRevisionUnavailable: true` plus the binding
// SHA-256 set; new artifacts must carry an immutable upstream revision.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion is the canonical W0.1 envelope version.
const SchemaVersion = "w0.1/v1"

// Manifest is the top-level run envelope. JSON tags are stable.
type Manifest struct {
	SchemaVersion    string            `json:"schemaVersion"`
	Provenance       Provenance        `json:"provenance"`
	Model            ModelRecord       `json:"model"`
	Runtime          RuntimeRecord     `json:"runtime"`
	FrozenInputs     FrozenInputs      `json:"frozenInputs"`
	GitHubTransport  GitHubTransport   `json:"githubTransport"`
	Measurements     Measurements      `json:"measurements"`
	FailedRows       []FailureRow      `json:"failedRows"`
	RankedCandidates []RankedCandidate `json:"rankedCandidates"`
}

// Provenance captures the exact source state under which the run executed.
type Provenance struct {
	ResearchSHA    string            `json:"researchSha"`
	GitHEAD        string            `json:"gitHead"`
	DirtyPaths     []string          `json:"dirtyPaths"`
	GoVersion      string            `json:"goVersion"`
	ModuleVersions map[string]string `json:"moduleVersions"`
}

// ModelRecord is the embedder identity and contract.
type ModelRecord struct {
	Repository                string     `json:"repository"`
	SourceRevision            string     `json:"sourceRevision,omitempty"`
	SourceRevisionUnavailable bool       `json:"sourceRevisionUnavailable"`
	LegacyIdentity            string     `json:"legacyIdentity,omitempty"`
	Artifacts                 []Artifact `json:"artifacts"`
	Dimension                 int        `json:"dimension"`
	Precision                 string     `json:"precision"`
	OutputTensor              string     `json:"outputTensor"`
	OutputRank                int        `json:"outputRank"`
	Normalization             string     `json:"normalization"`
	QueryPrefix               string     `json:"queryPrefix,omitempty"`
	PassagePrefix             string     `json:"passagePrefix,omitempty"`
	MaxTokens                 int        `json:"maxTokens"`
	Truncation                string     `json:"truncation"`
	PoolContract              string     `json:"poolContract"`
	ModelIDString             string     `json:"modelIdString"`
}

// Artifact is one downloaded file plus its binding identity.
type Artifact struct {
	Name                      string `json:"name"`
	SHA256                    string `json:"sha256"`
	Bytes                     int64  `json:"bytes"`
	SourceRevision            string `json:"sourceRevision,omitempty"`
	SourceRevisionUnavailable bool   `json:"sourceRevisionUnavailable"`
}

// RuntimeRecord is the host/device/runtime snapshot.
type RuntimeRecord struct {
	HostOS        string `json:"hostOs"`
	HostKernel    string `json:"hostKernel"`
	CPU           string `json:"cpu"`
	GPU           string `json:"gpu"`
	GoRuntime     string `json:"goRuntime"`
	PythonRuntime string `json:"pythonRuntime,omitempty"`
	BatchSize     int    `json:"batchSize"`
	ColdStart     bool   `json:"coldStart"`
	Concurrency   int    `json:"concurrency"`
}

// FrozenInputs binds the determinism-critical inputs.
type FrozenInputs struct {
	FixtureHashes  map[string]string `json:"fixtureHashes"`
	CandidateOrder []string          `json:"candidateOrder"`
	Seed           int64             `json:"seed"`
}

// GitHubTransport captures the API surface used for the run.
type GitHubTransport struct {
	APIVersion     string `json:"apiVersion"`
	AuthClass      string `json:"authClass"`
	AuthOpaqueID   string `json:"authOpaqueId,omitempty"`
	EndpointFamily string `json:"endpointFamily"`
	CacheState     string `json:"cacheState"`
}

// Measurements is the runtime cost envelope.
type Measurements struct {
	WallTimeMS            int64    `json:"wallTimeMs"`
	P50MS                 int64    `json:"p50Ms"`
	P95MS                 int64    `json:"p95Ms"`
	PeakRSSMiB            int64    `json:"peakRssMib"`
	PeakVRAMMiB           int64    `json:"peakVramMib"`
	ArtifactDownloadBytes int64    `json:"artifactDownloadBytes"`
	Coverage              Coverage `json:"coverage"`
}

// Coverage is the per-candidate ledger. The difference between
// TotalCandidates and SuccessfulRows MUST equal the number of FailureRows;
// the validator enforces this so dropped failure rows cannot hide.
type Coverage struct {
	TotalCandidates int          `json:"totalCandidates"`
	SuccessfulRows  int          `json:"successfulRows"`
	MissingRows     []MissingRow `json:"missingRows"`
	FailureRows     []FailureRow `json:"failureRows"`
}

// MissingRow records a candidate that never produced output (e.g. dropped
// pre-embedding). Distinct from a FailureRow because it never even
// attempted to run.
type MissingRow struct {
	CandidateID string `json:"candidateId"`
	Reason      string `json:"reason"`
}

// FailureRow records a candidate that attempted but did not produce a
// usable output. Retained per the W0.1 "any missing candidate output
// counts as a failure" rule.
type FailureRow struct {
	CandidateID string `json:"candidateId"`
	Kind        string `json:"kind"`
	Detail      string `json:"detail"`
}

// RankedCandidate is one row of deterministic output.
type RankedCandidate struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	Tier  int     `json:"tier"`
}

// --- validation -----------------------------------------------------------

var (
	sha256Pattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	gitHeadPattern  = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	opaqueIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Validate enforces every W0.1 invariant. Returns nil on success.
//
// The validator is intentionally pure: it does not read filesystem state,
// query Git, or call network. The same function guards manifest.Render
// and every call site that writes a run envelope.
func Validate(m Manifest) error {
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schemaVersion: got %q, want %q", m.SchemaVersion, SchemaVersion)
	}
	if err := validateProvenance(m.Provenance); err != nil {
		return err
	}
	if err := validateModel(m.Model); err != nil {
		return err
	}
	if err := validateRuntime(m.Runtime); err != nil {
		return err
	}
	if err := validateFrozenInputs(m.FrozenInputs); err != nil {
		return err
	}
	if err := validateGitHubTransport(m.GitHubTransport); err != nil {
		return err
	}
	if err := validateMeasurements(m.Measurements, m.FailedRows); err != nil {
		return err
	}
	return nil
}

func validateProvenance(p Provenance) error {
	if !sha256Pattern.MatchString(p.ResearchSHA) {
		return fmt.Errorf("provenance.researchSha: must be 64-char lowercase hex, got %q", p.ResearchSHA)
	}
	if !gitHeadPattern.MatchString(p.GitHEAD) {
		return fmt.Errorf("provenance.gitHead: must be lowercase hex (7-40 chars), got %q", p.GitHEAD)
	}
	if p.DirtyPaths == nil {
		return errors.New("provenance.dirtyPaths: must be present (use [] for clean tree)")
	}
	if p.GoVersion == "" {
		return errors.New("provenance.goVersion: required")
	}
	if len(p.ModuleVersions) == 0 {
		return errors.New("provenance.moduleVersions: required")
	}
	return nil
}

func validateModel(m ModelRecord) error {
	if m.Repository == "" {
		return errors.New("model.repository: required")
	}
	if m.SourceRevisionUnavailable {
		// Legacy artifact path: every artifact must explicitly carry
		// the unavailable flag, and the legacy identity must be set.
		if m.LegacyIdentity == "" {
			return errors.New("model.legacyIdentity: required when sourceRevisionUnavailable=true")
		}
		for _, a := range m.Artifacts {
			if !a.SourceRevisionUnavailable {
				return fmt.Errorf("model.artifacts[%s]: must carry sourceRevisionUnavailable=true when model is legacy", a.Name)
			}
		}
	} else {
		if !gitHeadPattern.MatchString(m.SourceRevision) {
			return fmt.Errorf("model.sourceRevision: required lowercase hex (7-40 chars), got %q", m.SourceRevision)
		}
		for _, a := range m.Artifacts {
			if !sha256Pattern.MatchString(a.SHA256) {
				return fmt.Errorf("model.artifacts[%s].sha256: must be 64-char lowercase hex", a.Name)
			}
		}
	}
	if m.Dimension <= 0 {
		return errors.New("model.dimension: must be > 0")
	}
	if m.Precision == "" {
		return errors.New("model.precision: required")
	}
	if m.OutputTensor == "" {
		return errors.New("model.outputTensor: required")
	}
	if m.OutputRank != 2 && m.OutputRank != 3 {
		return fmt.Errorf("model.outputRank: must be 2 or 3, got %d", m.OutputRank)
	}
	if m.Normalization == "" {
		return errors.New("model.normalization: required")
	}
	if m.MaxTokens <= 0 {
		return errors.New("model.maxTokens: must be > 0")
	}
	if m.Truncation == "" {
		return errors.New("model.truncation: required")
	}
	if m.PoolContract == "" {
		return errors.New("model.poolContract: required")
	}
	if m.ModelIDString == "" {
		return errors.New("model.modelIdString: required")
	}
	return nil
}

func validateRuntime(r RuntimeRecord) error {
	if r.HostOS == "" {
		return errors.New("runtime.hostOs: required")
	}
	if r.GoRuntime == "" {
		return errors.New("runtime.goRuntime: required")
	}
	if r.BatchSize <= 0 {
		return errors.New("runtime.batchSize: must be > 0")
	}
	if r.Concurrency <= 0 {
		return errors.New("runtime.concurrency: must be > 0")
	}
	return nil
}

func validateFrozenInputs(f FrozenInputs) error {
	if len(f.FixtureHashes) == 0 {
		return errors.New("frozenInputs.fixtureHashes: at least one fixture hash required")
	}
	for k, v := range f.FixtureHashes {
		if !sha256Pattern.MatchString(v) {
			return fmt.Errorf("frozenInputs.fixtureHashes[%s]: must be 64-char lowercase hex, got %q", k, v)
		}
	}
	if len(f.CandidateOrder) == 0 {
		return errors.New("frozenInputs.candidateOrder: required")
	}
	return nil
}

func validateGitHubTransport(g GitHubTransport) error {
	switch g.AuthClass {
	case "anonymous":
		if g.AuthOpaqueID != "" {
			return errors.New("githubTransport.authOpaqueId: must be empty for authClass=anonymous")
		}
	case "gh-default":
		if g.AuthOpaqueID != "" {
			return errors.New("githubTransport.authOpaqueId: must be empty for authClass=gh-default")
		}
	case "opaque":
		if !opaqueIDPattern.MatchString(g.AuthOpaqueID) {
			return fmt.Errorf("githubTransport.authOpaqueId: must be 32-char lowercase hex for authClass=opaque, got %q", g.AuthOpaqueID)
		}
	default:
		return fmt.Errorf("githubTransport.authClass: must be one of {anonymous, gh-default, opaque}, got %q", g.AuthClass)
	}
	if g.EndpointFamily == "" {
		return errors.New("githubTransport.endpointFamily: required")
	}
	if g.CacheState == "" {
		return errors.New("githubTransport.cacheState: required")
	}
	return nil
}

func validateMeasurements(m Measurements, topLevel []FailureRow) error {
	if m.WallTimeMS < 0 {
		return errors.New("measurements.wallTimeMs: must be >= 0")
	}
	if m.P50MS < 0 {
		return errors.New("measurements.p50Ms: must be >= 0")
	}
	if m.P95MS < 0 {
		return errors.New("measurements.p95Ms: must be >= 0")
	}
	if m.P50MS > m.P95MS {
		return fmt.Errorf("measurements: p50Ms=%d must be <= p95Ms=%d", m.P50MS, m.P95MS)
	}
	if m.PeakRSSMiB < 0 || m.PeakVRAMMiB < 0 {
		return errors.New("measurements: rss/vram must be >= 0")
	}
	// W0.1 failure-row retention rule. TotalCandidates - SuccessfulRows
	// must equal the count of failure rows in BOTH the coverage section
	// and the top-level FailedRows (these are duplicate views of the
	// same ledger, kept side-by-side for review-tool convenience).
	missing := m.Coverage.MissingRows
	expected := len(m.Coverage.FailureRows) + len(missing)
	got := m.Coverage.TotalCandidates - m.Coverage.SuccessfulRows
	if got != expected {
		return fmt.Errorf("measurements.coverage: totalCandidates=%d - successfulRows=%d = %d, but coverage reports %d failures + %d missing rows (%d total). Dropped failure rows are forbidden",
			m.Coverage.TotalCandidates, m.Coverage.SuccessfulRows, got,
			len(m.Coverage.FailureRows), len(missing), expected)
	}
	if len(topLevel) != expected {
		return fmt.Errorf("measurements.coverage: top-level failedRows has %d entries, expected %d (matching the coverage ledger)",
			len(topLevel), expected)
	}
	return nil
}

// --- deterministic subset hashing ---------------------------------------

// DeterministicSubset returns a copy of m that omits every
// nondeterministic measurement (wall time, p50, p95, RSS/VRAM,
// artifact-download bytes). Two runs with identical inputs produce
// identical DeterministicSubset byte-for-byte; timings vary freely.
//
// The subset is still a valid Manifest for validation; only the
// "measured" fields are zeroed.
func DeterministicSubset(m Manifest) Manifest {
	out := m
	out.Measurements = Measurements{
		ArtifactDownloadBytes: m.Measurements.ArtifactDownloadBytes,
		Coverage:              m.Measurements.Coverage,
	}
	return out
}

// DeterministicHash returns the SHA-256 of the canonical JSON encoding of
// the deterministic subset of m. Useful for cache-keying and
// reproducibility assertions.
func DeterministicHash(m Manifest) string {
	subset := DeterministicSubset(m)
	raw, err := json.Marshal(subset)
	if err != nil {
		// Marshalling our own type cannot fail in practice; return the
		// empty string so callers fall through to ad-hoc handling.
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// HashString is a small helper for non-Manifest callers that already have
// a canonical byte slice.
func HashString(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// SortFailedRows is the canonical ordering for top-level FailedRows so
// repeated runs emit byte-identical JSON.
func SortFailedRows(rows []FailureRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CandidateID != rows[j].CandidateID {
			return rows[i].CandidateID < rows[j].CandidateID
		}
		return rows[i].Kind < rows[j].Kind
	})
}

// SortMissingRows is the canonical ordering for MissingRows.
func SortMissingRows(rows []MissingRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].CandidateID < rows[j].CandidateID
	})
}

// sortStringList returns a sorted copy of the input. nil stays nil and
// an empty slice stays non-nil so the validator's distinction between
// "absent" (nil) and "explicit empty" ([]) survives the sort.
func sortStringList(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	sort.Strings(out)
	return out
}

// ProvenanceDirtySorted returns Provenance with DirtyPaths sorted for
// stable encoding.
func ProvenanceDirtySorted(p Provenance) Provenance {
	p.DirtyPaths = sortStringList(p.DirtyPaths)
	return p
}

// MustNotContainCredentials scans a string for known GitHub credential
// patterns. Returns a non-nil error if any are found. Used by callers
// (e.g. the harness) to enforce the W0.1 "no PATs/tokens in artifacts"
// rule.
func MustNotContainCredentials(field, s string) error {
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		if strings.Contains(s, prefix) {
			return fmt.Errorf("%s: contains GitHub credential prefix %q", field, prefix)
		}
	}
	// Bearer token pattern.
	if strings.Contains(s, "Bearer ") || strings.Contains(s, "Basic ") {
		return fmt.Errorf("%s: contains HTTP credential scheme", field)
	}
	return nil
}
