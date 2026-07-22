// Package manifest defines the run-manifest schema for the Spoon
// performance/accuracy program. A run manifest is the machine-readable
// record of one experiment run. JSON is the source of truth; this
// file is the canonical schema.
//
// W0.1 covers the following required fields:
//   - provenance (research SHA, Git HEAD, dirty paths, Go/module versions);
//   - model + tokenizer identity (repository + immutable upstream
//     revision, artifact SHA-256s, dimension, precision, output
//     tensor/rank, normalization, prompt prefixes, context,
//     truncation policy);
//   - runtime (host/device/runtime versions, batch size, cold/warm
//     state, concurrency);
//   - frozen inputs (source fixture hashes, candidate ordering);
//   - GitHub transport (API version, auth identity class, endpoint
//     family, cache state);
//   - measurements (wall time, p50/p95, peak RSS/VRAM, artifact
//     download size, coverage ledger).
//
// Legacy BGE/OpenVINO artifacts predate revision manifests and are
// admitted via sourceRevisionUnavailable=true with the binding SHA-256
// set; new artifacts must carry an immutable upstream revision.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion is the canonical W0.1 envelope version.
const SchemaVersion = "w0.1/v2"

// LegacyOnlyRepositories is the allowlist of repositories that may
// carry the sourceRevisionUnavailable exemption. BGE-small-en-v1.5
// (BAAI) and OpenVINO-exported BGE are the only known legacy
// baselines in this program; any other model claiming legacy status
// is rejected.
var LegacyOnlyRepositories = map[string]bool{
	"BAAI/bge-small-en-v1.5":          true,
	"OpenVINO/bge-small-en-v1.5-int8": true,
	"OpenVINO/bge-small-en-v1.5-fp16": true,
}

// Manifest is the top-level run envelope.
type Manifest struct {
	SchemaVersion    string            `json:"schemaVersion"`
	Provenance       Provenance        `json:"provenance"`
	Model            ModelRecord       `json:"model"`
	Tokenizer        TokenizerRecord   `json:"tokenizer"`
	Runtime          RuntimeRecord     `json:"runtime"`
	FrozenInputs     FrozenInputs      `json:"frozenInputs"`
	GitHubTransport  GitHubTransport   `json:"githubTransport"`
	Measurements     Measurements      `json:"measurements"`
	FailedRows       []FailureRow      `json:"failedRows"`
	RankedCandidates []RankedCandidate `json:"rankedCandidates"`
}

// Provenance captures the exact source state under which the run
// executed.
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
	SourceRevision            string     `json:"sourceRevision"`
	SourceRevisionUnavailable bool       `json:"sourceRevisionUnavailable"`
	LegacyIdentity            string     `json:"legacyIdentity,omitempty"`
	Artifacts                 []Artifact `json:"artifacts"`
	Dimension                 int        `json:"dimension"`
	Precision                 string     `json:"precision"`
	OutputTensor              string     `json:"outputTensor"`
	OutputRank                int        `json:"outputRank"`
	Normalization             string     `json:"normalization"`
	// QueryPrefix and PassagePrefix are encoded unconditionally;
	// empty string means "this model uses no prefix". omitempty
	// would erase the contract, so neither field uses it.
	QueryPrefix   string `json:"queryPrefix"`
	PassagePrefix string `json:"passagePrefix"`
	MaxTokens     int    `json:"maxTokens"`
	Truncation    string `json:"truncation"`
	PoolContract  string `json:"poolContract"`
	// ModelIDString is the canonical identity tuple:
	// repo@revision:precision:dim:pool:tensor:maxTokens:truncation:norm:queryPrefix:passagePrefix
	ModelIDString string `json:"modelIdString"`
}

// TokenizerRecord captures the tokenizer identity, separate from the
// model weights. Two runs with different tokenizers must produce
// different deterministic hashes even when their model weights match.
type TokenizerRecord struct {
	Repository                string     `json:"repository"`
	SourceRevision            string     `json:"sourceRevision"`
	SourceRevisionUnavailable bool       `json:"sourceRevisionUnavailable"`
	Artifacts                 []Artifact `json:"artifacts"`
	// TokenizerIDString is the canonical identity tuple for the
	// tokenizer: repo@revision:files
	TokenizerIDString string `json:"tokenizerIdString"`
}

// Artifact is one downloaded file plus its binding identity.
type Artifact struct {
	Name                      string `json:"name"`
	SHA256                    string `json:"sha256"`
	Bytes                     int64  `json:"bytes"`
	SourceRevision            string `json:"sourceRevision,omitempty"`
	SourceRevisionUnavailable bool   `json:"sourceRevisionUnavailable"`
}

// GPUKind enumerates the typed values for the GPU field. Empty means
// "no GPU"; we require an explicit typed value rather than an empty
// string so the manifest cannot silently claim an unrecorded device.
type GPUKind string

const (
	GPUNone     GPUKind = "none"
	GPUArcA770  GPUKind = "intel-arc-a770"
	GPURadeonRX GPUKind = "amd-radeon-rx"
	GPUNVIDIA   GPUKind = "nvidia"
	GPUOther    GPUKind = "other"
)

// RuntimeRecord is the host/device/runtime snapshot.
type RuntimeRecord struct {
	HostOS        string  `json:"hostOs"`
	HostKernel    string  `json:"hostKernel"`
	CPU           string  `json:"cpu"`
	GPU           GPUKind `json:"gpu"`
	GoRuntime     string  `json:"goRuntime"`
	PythonRuntime string  `json:"pythonRuntime,omitempty"`
	BatchSize     int     `json:"batchSize"`
	ColdStart     bool    `json:"coldStart"`
	Concurrency   int     `json:"concurrency"`
}

// FrozenInputs binds the determinism-critical inputs.
type FrozenInputs struct {
	FixtureHashes  map[string]string `json:"fixtureHashes"`
	CandidateOrder []string          `json:"candidateOrder"`
	Seed           int64             `json:"seed"`
}

// EndpointFamily enumerates the GitHub transport families we record.
type EndpointFamily string

const (
	EndpointREST    EndpointFamily = "rest"
	EndpointGraphQL EndpointFamily = "graphql"
	EndpointMixed   EndpointFamily = "mixed"
)

// CacheState enumerates cache states.
type CacheState string

const (
	CacheCold  CacheState = "cold"
	CacheWarm  CacheState = "warm"
	CacheMixed CacheState = "mixed"
)

// GitHubTransport captures the API surface used for the run.
type GitHubTransport struct {
	APIVersion     string         `json:"apiVersion"`
	AuthClass      string         `json:"authClass"`
	AuthOpaqueID   string         `json:"authOpaqueId,omitempty"`
	EndpointFamily EndpointFamily `json:"endpointFamily"`
	CacheState     CacheState     `json:"cacheState"`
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

// Coverage is the per-candidate ledger. Totals are DERIVED from the
// ledger, not supplied by the caller; this prevents dropped failure
// rows from hiding.
type Coverage struct {
	// TotalCandidates is the count of FrozenInputs.CandidateOrder.
	TotalCandidates int `json:"totalCandidates"`
	// SuccessfulRows is len(RankedCandidates).
	SuccessfulRows int `json:"successfulRows"`
	// FailureRows: candidates that attempted but produced no output.
	FailureRows []FailureRow `json:"failureRows"`
	// MissingRows: candidates that never reached the scoring stage.
	MissingRows []MissingRow `json:"missingRows"`
}

// MissingRow records a candidate that never produced output.
type MissingRow struct {
	CandidateID string `json:"candidateId"`
	Reason      string `json:"reason"`
}

// FailureRow records a candidate that attempted but did not produce a
// usable output. Retained per the W0.1 "any missing candidate output
// counts as a failure" rule.
type FailureRow struct {
	CandidateID string  `json:"candidateId"`
	Kind        string  `json:"kind"`
	Detail      string  `json:"detail"`
	Score       float64 `json:"score"`
	Tier        int     `json:"tier"`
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

// Validate enforces every W0.1 invariant.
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
	if err := validateTokenizer(m.Tokenizer); err != nil {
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
	if err := validateRanks(m.RankedCandidates); err != nil {
		return err
	}
	if err := validateMeasurements(m.Measurements); err != nil {
		return err
	}
	if err := validateCoveragePartition(m); err != nil {
		return err
	}
	if err := validateFailedRowsConsistency(m); err != nil {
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

func validateArtifacts(prefix string, artifacts []Artifact, sourceRevisionUnavailable bool) error {
	if len(artifacts) == 0 {
		return fmt.Errorf("%s.artifacts: at least one artifact required", prefix)
	}
	seenNames := make(map[string]bool, len(artifacts))
	for i, a := range artifacts {
		if a.Name == "" {
			return fmt.Errorf("%s.artifacts[%d].name: required", prefix, i)
		}
		if seenNames[a.Name] {
			return fmt.Errorf("%s.artifacts[%s]: duplicate name", prefix, a.Name)
		}
		seenNames[a.Name] = true
		if !sha256Pattern.MatchString(a.SHA256) {
			return fmt.Errorf("%s.artifacts[%s].sha256: must be 64-char lowercase hex, got %q", prefix, a.Name, a.SHA256)
		}
		if a.Bytes < 0 {
			return fmt.Errorf("%s.artifacts[%s].bytes: must be >= 0, got %d", prefix, a.Name, a.Bytes)
		}
		// Each artifact must explicitly carry the unavailable flag
		// when the model/tokenizer is legacy.
		if sourceRevisionUnavailable && !a.SourceRevisionUnavailable {
			return fmt.Errorf("%s.artifacts[%s]: must carry sourceRevisionUnavailable=true when record is legacy", prefix, a.Name)
		}
	}
	return nil
}

func validateModel(m ModelRecord) error {
	if m.Repository == "" {
		return errors.New("model.repository: required")
	}
	if m.SourceRevisionUnavailable {
		if !LegacyOnlyRepositories[m.Repository] {
			return fmt.Errorf("model.repository: %q is not in the legacy allowlist; cannot use sourceRevisionUnavailable=true", m.Repository)
		}
		if m.LegacyIdentity == "" {
			return errors.New("model.legacyIdentity: required when sourceRevisionUnavailable=true")
		}
		if err := validateArtifacts("model", m.Artifacts, true); err != nil {
			return err
		}
	} else {
		if !gitHeadPattern.MatchString(m.SourceRevision) {
			return fmt.Errorf("model.sourceRevision: required lowercase hex (7-40 chars), got %q", m.SourceRevision)
		}
		if err := validateArtifacts("model", m.Artifacts, false); err != nil {
			return err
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

func validateTokenizer(t TokenizerRecord) error {
	if t.Repository == "" {
		return errors.New("tokenizer.repository: required")
	}
	if t.SourceRevisionUnavailable {
		if err := validateArtifacts("tokenizer", t.Artifacts, true); err != nil {
			return err
		}
	} else {
		if !gitHeadPattern.MatchString(t.SourceRevision) {
			return fmt.Errorf("tokenizer.sourceRevision: required lowercase hex (7-40 chars), got %q", t.SourceRevision)
		}
		if err := validateArtifacts("tokenizer", t.Artifacts, false); err != nil {
			return err
		}
	}
	if t.TokenizerIDString == "" {
		return errors.New("tokenizer.tokenizerIdString: required")
	}
	return nil
}

func validateRuntime(r RuntimeRecord) error {
	if r.HostOS == "" {
		return errors.New("runtime.hostOs: required")
	}
	if r.HostKernel == "" {
		return errors.New("runtime.hostKernel: required")
	}
	if r.CPU == "" {
		return errors.New("runtime.cpu: required")
	}
	switch r.GPU {
	case GPUNone, GPUArcA770, GPURadeonRX, GPUNVIDIA, GPUOther:
		// ok
	case "":
		return errors.New("runtime.gpu: required (use \"none\" for absent hardware)")
	default:
		return fmt.Errorf("runtime.gpu: unknown value %q", r.GPU)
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
	// candidateOrder may be empty for templates or initial-state
	// envelopes; partition validation still rejects dropped rows.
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
	if g.APIVersion == "" {
		return errors.New("githubTransport.apiVersion: required")
	}
	switch g.EndpointFamily {
	case EndpointREST, EndpointGraphQL, EndpointMixed:
		// ok
	case "":
		return errors.New("githubTransport.endpointFamily: required")
	default:
		return fmt.Errorf("githubTransport.endpointFamily: unknown value %q", g.EndpointFamily)
	}
	switch g.CacheState {
	case CacheCold, CacheWarm, CacheMixed:
		// ok
	case "":
		return errors.New("githubTransport.cacheState: required")
	default:
		return fmt.Errorf("githubTransport.cacheState: unknown value %q", g.CacheState)
	}
	return nil
}

func validateRanks(rcs []RankedCandidate) error {
	seen := make(map[string]bool, len(rcs))
	for i, r := range rcs {
		if r.ID == "" {
			return fmt.Errorf("rankedCandidates[%d].id: required", i)
		}
		if seen[r.ID] {
			return fmt.Errorf("rankedCandidates[%d].id: duplicate %q", i, r.ID)
		}
		seen[r.ID] = true
		if math.IsNaN(r.Score) || math.IsInf(r.Score, 0) {
			return fmt.Errorf("rankedCandidates[%d].score: must be finite, got %v", i, r.Score)
		}
		if r.Tier < 0 {
			return fmt.Errorf("rankedCandidates[%d].tier: must be >= 0, got %d", i, r.Tier)
		}
	}
	return nil
}

func validateMeasurements(m Measurements) error {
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
	return nil
}

// validateCoveragePartition derives totals from the candidate-id
// partition: every frozen candidate must appear exactly once as a
// ranked row, a failure row, or a missing row. Unknown IDs and
// duplicates are rejected.
func validateCoveragePartition(m Manifest) error {
	expected := make(map[string]bool, len(m.FrozenInputs.CandidateOrder))
	for _, id := range m.FrozenInputs.CandidateOrder {
		expected[id] = true
	}
	seen := make(map[string]string, len(m.FrozenInputs.CandidateOrder))
	for _, r := range m.RankedCandidates {
		if !expected[r.ID] {
			return fmt.Errorf("coverage partition: ranked id %q is not in frozenInputs.candidateOrder", r.ID)
		}
		if prev, dup := seen[r.ID]; dup {
			return fmt.Errorf("coverage partition: ranked id %q appears twice (prev=%q)", r.ID, prev)
		}
		seen[r.ID] = "ranked"
	}
	for _, f := range m.Measurements.Coverage.FailureRows {
		if !expected[f.CandidateID] {
			return fmt.Errorf("coverage partition: failure id %q is not in frozenInputs.candidateOrder", f.CandidateID)
		}
		if prev, dup := seen[f.CandidateID]; dup {
			return fmt.Errorf("coverage partition: id %q appears in both ranked and failure (prev=%q)", f.CandidateID, prev)
		}
		if math.IsNaN(f.Score) || math.IsInf(f.Score, 0) {
			return fmt.Errorf("coverage partition: failure %q has non-finite score %v", f.CandidateID, f.Score)
		}
		seen[f.CandidateID] = "failure"
	}
	for _, m := range m.Measurements.Coverage.MissingRows {
		if !expected[m.CandidateID] {
			return fmt.Errorf("coverage partition: missing id %q is not in frozenInputs.candidateOrder", m.CandidateID)
		}
		if prev, dup := seen[m.CandidateID]; dup {
			return fmt.Errorf("coverage partition: id %q appears twice (prev=%q)", m.CandidateID, prev)
		}
		seen[m.CandidateID] = "missing"
	}
	// Every frozen candidate must appear exactly once.
	if len(seen) != len(expected) {
		var missing []string
		for id := range expected {
			if _, ok := seen[id]; !ok {
				missing = append(missing, id)
			}
		}
		sort.Strings(missing)
		return fmt.Errorf("coverage partition: %d candidate(s) missing from ranked/failure/missing ledger: %v",
			len(missing), missing)
	}
	// Totals must match the partition. We trust the ledger, not the
	// caller-supplied counts.
	if got := len(m.RankedCandidates); m.Measurements.Coverage.SuccessfulRows != got {
		return fmt.Errorf("measurements.coverage.successfulRows=%d does not match len(rankedCandidates)=%d",
			m.Measurements.Coverage.SuccessfulRows, got)
	}
	if got := len(m.FrozenInputs.CandidateOrder); m.Measurements.Coverage.TotalCandidates != got {
		return fmt.Errorf("measurements.coverage.totalCandidates=%d does not match len(frozenInputs.candidateOrder)=%d",
			m.Measurements.Coverage.TotalCandidates, got)
	}
	return nil
}

// validateFailedRowsConsistency ensures the top-level FailedRows
// mirror the coverage ledger (attempted + missing) by candidate ID.
func validateFailedRowsConsistency(m Manifest) error {
	want := make(map[string]bool, len(m.Measurements.Coverage.FailureRows)+len(m.Measurements.Coverage.MissingRows))
	for _, f := range m.Measurements.Coverage.FailureRows {
		want[f.CandidateID] = true
	}
	for _, mi := range m.Measurements.Coverage.MissingRows {
		want[mi.CandidateID] = true
	}
	if len(m.FailedRows) != len(want) {
		return fmt.Errorf("failedRows: top-level has %d entries, expected %d (matching coverage.ledger)",
			len(m.FailedRows), len(want))
	}
	got := make(map[string]bool, len(m.FailedRows))
	for _, f := range m.FailedRows {
		got[f.CandidateID] = true
		if !want[f.CandidateID] {
			return fmt.Errorf("failedRows: top-level entry for %q is not in the coverage ledger", f.CandidateID)
		}
	}
	return nil
}

// --- deterministic subset hashing ---------------------------------------

// DeterministicSubset returns m with all nondeterministic measurements
// (wall time, p50, p95, RSS, VRAM) zeroed.
func DeterministicSubset(m Manifest) Manifest {
	out := m
	out.Measurements = Measurements{
		ArtifactDownloadBytes: m.Measurements.ArtifactDownloadBytes,
		Coverage:              m.Measurements.Coverage,
	}
	return out
}

// DeterministicHash returns the SHA-256 of the canonical JSON encoding
// of the deterministic subset of m. Returns an error rather than an
// empty string so encoding failure cannot masquerade as a stable hash.
func DeterministicHash(m Manifest) (string, error) {
	subset := DeterministicSubset(m)
	raw, err := json.Marshal(subset)
	if err != nil {
		return "", fmt.Errorf("DeterministicHash: marshal: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// SortFailedRows sorts FailureRows by (candidate ID, kind).
func SortFailedRows(rows []FailureRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CandidateID != rows[j].CandidateID {
			return rows[i].CandidateID < rows[j].CandidateID
		}
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		if rows[i].Score != rows[j].Score {
			return rows[i].Score < rows[j].Score
		}
		return rows[i].Detail < rows[j].Detail
	})
}

// SortMissingRows sorts MissingRows by candidate ID.
func SortMissingRows(rows []MissingRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].CandidateID < rows[j].CandidateID
	})
}

// sortStringList returns a sorted copy. nil stays nil; empty stays
// non-nil empty.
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
// patterns.
func MustNotContainCredentials(field, s string) error {
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		if strings.Contains(s, prefix) {
			return fmt.Errorf("%s: contains GitHub credential prefix %q", field, prefix)
		}
	}
	if strings.Contains(s, "Bearer ") || strings.Contains(s, "Basic ") {
		return fmt.Errorf("%s: contains HTTP credential scheme", field)
	}
	return nil
}
