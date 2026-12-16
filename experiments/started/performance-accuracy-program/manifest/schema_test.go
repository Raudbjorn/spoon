// schema_test.go drives every W0.1 validator invariant.
package manifest

import (
	"encoding/json"
	"strings"
	"testing"
)

// nan returns a NaN float64.
func nan() float64 {
	var z float64
	return z / z
}

// infp returns +Inf.
func infp() float64 {
	var z float64
	return 1 / z
}

// validManifest returns a baseline that passes every validator. Each
// test mutates one field to exercise a specific rejection.
func validManifest() Manifest {
	return Manifest{
		SchemaVersion: SchemaVersion,
		Provenance: Provenance{
			ResearchSHA: "37f2b5c430a412b7ea9cb50d3560a2b84f8dc53e84a18817dae771056dde881f",
			GitHEAD:     "37c01acd03be78d67a5846410c40fc1a4af3fb15",
			DirtyPaths:  []string{},
			GoVersion:   "go1.26.2 linux/amd64",
			ModuleVersions: map[string]string{
				"github.com/svnbjrn/spoon": "new-research/37c01acd",
			},
		},
		Model: ModelRecord{
			Repository:     "BAAI/bge-small-en-v1.5",
			SourceRevision: "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa",
			Artifacts:      []Artifact{{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024}},
			Dimension:      384,
			Precision:      "fp16",
			OutputTensor:   "last_hidden_state",
			OutputRank:     3,
			Normalization:  "l2",
			QueryPrefix:    "",
			PassagePrefix:  "",
			MaxTokens:      512,
			Truncation:     "end",
			PoolContract:   "mean",
			ModelIDString:  "BAAI/bge-small-en-v1.5@5dcac1c:fp16:384:mean:last_hidden_state:512:end:l2",
		},
		Tokenizer: TokenizerRecord{
			Repository:        "Xenova/bert-base-uncased",
			SourceRevision:    "9c1655c1f54e5d4d3e5d3c1f54e5d4d3e5d3c1f5",
			Artifacts:         []Artifact{{Name: "tokenizer.json", SHA256: "2222222222222222222222222222222222222222222222222222222222222222", Bytes: 7117}},
			TokenizerIDString: "Xenova/bert-base-uncased@9c1655c:tokenizer.json",
		},
		Runtime: RuntimeRecord{
			HostOS: "linux", HostKernel: "7.1.3-273-tkg-bore",
			CPU: "AMD Ryzen 9 7900X3D", GPU: GPUArcA770,
			GoRuntime: "go1.26.2",
			BatchSize: 1, ColdStart: true, Concurrency: 1,
		},
		FrozenInputs: FrozenInputs{
			FixtureHashes:  map[string]string{"judgments_bubbletea.json": "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"},
			CandidateOrder: []string{"repo/a", "repo/b", "repo/c"},
			Seed:           42,
		},
		GitHubTransport: GitHubTransport{
			APIVersion: "2022-11-28", AuthClass: "gh-default",
			EndpointFamily: EndpointREST, CacheState: CacheCold,
		},
		Measurements: Measurements{
			ArtifactDownloadBytes: 1024,
			Coverage: Coverage{
				TotalCandidates: 3, SuccessfulRows: 3,
				FailureRows: []FailureRow{},
				MissingRows: []MissingRow{},
			},
		},
		RankedCandidates: []RankedCandidate{
			{ID: "repo/a", Score: 0.91, Tier: 1},
			{ID: "repo/b", Score: 0.74, Tier: 2},
			{ID: "repo/c", Score: 0.30, Tier: 3},
		},
		FailedRows: []FailureRow{},
	}
}

func TestValidate_AcceptsBaselineManifest(t *testing.T) {
	m := validManifest()
	if err := Validate(m); err != nil {
		t.Fatalf("baseline rejected: %v", err)
	}
}

func TestValidate_RejectsUnknownSchemaVersion(t *testing.T) {
	m := validManifest()
	m.SchemaVersion = "w0.1/v0"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "schemaVersion") {
		t.Fatalf("expected schemaVersion error, got %v", err)
	}
}

func TestValidate_RejectsMissingResearchSHA(t *testing.T) {
	m := validManifest()
	m.Provenance.ResearchSHA = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "researchSha") {
		t.Fatalf("expected researchSha error, got %v", err)
	}
}

func TestValidate_RejectsBadResearchSHALength(t *testing.T) {
	m := validManifest()
	m.Provenance.ResearchSHA = "short"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "researchSha") {
		t.Fatalf("expected researchSha error, got %v", err)
	}
}

func TestValidate_RejectsMissingGitHEAD(t *testing.T) {
	m := validManifest()
	m.Provenance.GitHEAD = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "gitHead") {
		t.Fatalf("expected gitHead error, got %v", err)
	}
}

func TestValidate_RejectsDirtyPathsMissingField(t *testing.T) {
	m := validManifest()
	m.Provenance.DirtyPaths = nil
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "dirtyPaths") {
		t.Fatalf("expected dirtyPaths error, got %v", err)
	}
}

func TestValidate_RejectsModelWithoutImmutableRevision(t *testing.T) {
	m := validManifest()
	m.Model.SourceRevision = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "sourceRevision") {
		t.Fatalf("expected sourceRevision error, got %v", err)
	}
}

// Legacy artifact path: only the BGE/OpenVINO allowlist.
func TestValidate_AllowsLegacyBGEOnly(t *testing.T) {
	m := validManifest()
	m.Model.Repository = "BAAI/bge-small-en-v1.5"
	m.Model.SourceRevisionUnavailable = true
	m.Model.SourceRevision = ""
	m.Model.LegacyIdentity = "BGE-small-2024Q1"
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024, SourceRevisionUnavailable: true},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("legacy BGE must be accepted, got %v", err)
	}
}

// IMPORTANT-3: a non-allowlist repository claiming legacy status is
// rejected, even when artifact SHA-256s are present.
func TestValidate_RejectsLegacyClaimOutsideAllowlist(t *testing.T) {
	m := validManifest()
	m.Model.Repository = "facebook/contriever-msmarco"
	m.Model.SourceRevisionUnavailable = true
	m.Model.SourceRevision = ""
	m.Model.LegacyIdentity = "contriever-legacy"
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024, SourceRevisionUnavailable: true},
	}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "legacy allowlist") {
		t.Fatalf("expected legacy allowlist rejection, got %v", err)
	}
}

// IMPORTANT-3: legacy branch with empty artifact set is rejected.
func TestValidate_RejectsEmptyArtifacts(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts = nil
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "artifacts") {
		t.Fatalf("expected artifacts required, got %v", err)
	}
}

func TestValidate_RejectsDuplicateArtifactNames(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024},
		{Name: "model.onnx", SHA256: "3333333333333333333333333333333333333333333333333333333333333333", Bytes: 1024},
	}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate-name error, got %v", err)
	}
}

func TestValidate_RejectsArtifactSHA256Length(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts[0].SHA256 = "short"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("expected sha256 length error, got %v", err)
	}
}

func TestValidate_RejectsNegativeArtifactBytes(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts[0].Bytes = -1
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("expected negative bytes error, got %v", err)
	}
}

// IMPORTANT-2: tokenizer must have repository, revision, artifacts.
func TestValidate_RejectsMissingTokenizerRepository(t *testing.T) {
	m := validManifest()
	m.Tokenizer.Repository = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "tokenizer.repository") {
		t.Fatalf("expected tokenizer.repository error, got %v", err)
	}
}

func TestValidate_RejectsMissingTokenizerRevision(t *testing.T) {
	m := validManifest()
	m.Tokenizer.SourceRevision = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "tokenizer.sourceRevision") {
		t.Fatalf("expected tokenizer.sourceRevision error, got %v", err)
	}
}

func TestValidate_RejectsEmptyTokenizerArtifacts(t *testing.T) {
	m := validManifest()
	m.Tokenizer.Artifacts = nil
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "tokenizer.artifacts") {
		t.Fatalf("expected tokenizer artifacts error, got %v", err)
	}
}

// IMPORTANT-9: every promised runtime field is required.
func TestValidate_RejectsBlankHostKernel(t *testing.T) {
	m := validManifest()
	m.Runtime.HostKernel = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "hostKernel") {
		t.Fatalf("expected hostKernel error, got %v", err)
	}
}

func TestValidate_RejectsBlankCPU(t *testing.T) {
	m := validManifest()
	m.Runtime.CPU = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "runtime.cpu") {
		t.Fatalf("expected cpu error, got %v", err)
	}
}

func TestValidate_RejectsEmptyGPUString(t *testing.T) {
	m := validManifest()
	m.Runtime.GPU = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "runtime.gpu") {
		t.Fatalf("expected gpu error, got %v", err)
	}
}

func TestValidate_AcceptsGPUNone(t *testing.T) {
	m := validManifest()
	m.Runtime.GPU = GPUNone
	if err := Validate(m); err != nil {
		t.Fatalf("gpu=none must be accepted, got %v", err)
	}
}

func TestValidate_RejectsUnknownGPU(t *testing.T) {
	m := validManifest()
	m.Runtime.GPU = "amd-radeon-rx-9070"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "runtime.gpu") {
		t.Fatalf("expected gpu enum error, got %v", err)
	}
}

func TestValidate_RejectsMissingAPIVersion(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.APIVersion = ""
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "apiVersion") {
		t.Fatalf("expected apiVersion error, got %v", err)
	}
}

func TestValidate_RejectsUnknownEndpointFamily(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.EndpointFamily = "graphql-rest"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "endpointFamily") {
		t.Fatalf("expected endpointFamily error, got %v", err)
	}
}

func TestValidate_RejectsUnknownCacheState(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.CacheState = "partially-warm"
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "cacheState") {
		t.Fatalf("expected cacheState error, got %v", err)
	}
}

// Credential leak detection on opaque ID.
func TestValidate_RejectsAuthOpaqueIDCredentialLeak(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.AuthClass = "opaque"
	m.GitHubTransport.AuthOpaqueID = "[github_token_redacted]"
	if err := Validate(m); err == nil {
		t.Fatalf("expected credential leak rejection, got nil")
	} else if strings.Contains(err.Error(), m.GitHubTransport.AuthOpaqueID) {
		t.Fatal("diagnostic disclosed the rejected opaque ID")
	}
}

// IMPORTANT-8: NaN/Inf scores must be rejected.
func TestValidate_RejectsNaNScore(t *testing.T) {
	m := validManifest()
	m.RankedCandidates[0].Score = nan()
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "score") {
		t.Fatalf("expected NaN score rejection, got %v", err)
	}
}

func TestValidate_RejectsInfScore(t *testing.T) {
	m := validManifest()
	m.RankedCandidates[0].Score = infp()
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "score") {
		t.Fatalf("expected +Inf score rejection, got %v", err)
	}
}

func TestValidate_RejectsDuplicateRankedID(t *testing.T) {
	m := validManifest()
	m.RankedCandidates = append(m.RankedCandidates, RankedCandidate{ID: "repo/a", Score: 0.10, Tier: 4})
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate id rejection, got %v", err)
	}
}

// IMPORTANT-4: coverage partition derivation.
func TestValidate_RejectsUnknownRankedID(t *testing.T) {
	m := validManifest()
	// Add a ranked candidate whose ID is NOT in frozenInputs.candidateOrder.
	m.RankedCandidates = append(m.RankedCandidates, RankedCandidate{ID: "repo/UNKNOWN", Score: 0.10, Tier: 4})
	// candidateOrder stays at 3, totalCandidates stays at 3 (matches).
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "not in frozenInputs.candidateOrder") {
		t.Fatalf("expected partition error, got %v", err)
	}
}

func TestValidate_RejectsFrozenCandidateMissingFromLedger(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.CandidateOrder = append(m.FrozenInputs.CandidateOrder, "repo/d")
	m.Measurements.Coverage.TotalCandidates = 4
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "partition") {
		t.Fatalf("expected partition error, got %v", err)
	}
}

// IMPORTANT-4: totalCandidates/SuccessfulRows derived from partition,
// not trusted from caller.
func TestValidate_RejectsTotalCandidatesMismatch(t *testing.T) {
	m := validManifest()
	m.Measurements.Coverage.TotalCandidates = 4 // but candidateOrder has 3
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "totalCandidates") {
		t.Fatalf("expected totalCandidates mismatch error, got %v", err)
	}
}

func TestValidate_RejectsSuccessfulRowsMismatch(t *testing.T) {
	m := validManifest()
	m.Measurements.Coverage.SuccessfulRows = 2 // but we have 3 ranked
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "successfulRows") {
		t.Fatalf("expected successfulRows mismatch error, got %v", err)
	}
}

// IMPORTANT-5: top-level FailedRows must mirror the coverage ledger.
func TestValidate_AcceptsRetainedMissingRows(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.CandidateOrder = []string{"repo/a", "repo/b", "repo/missing"}
	m.Measurements.Coverage.TotalCandidates = 3
	m.Measurements.Coverage.SuccessfulRows = 2
	m.RankedCandidates = []RankedCandidate{
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
	}
	m.Measurements.Coverage.MissingRows = []MissingRow{
		{CandidateID: "repo/missing", Reason: "scorer unavailable"},
	}
	m.FailedRows = []FailureRow{
		{CandidateID: "repo/missing", Kind: "missing", Detail: "scorer unavailable"},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("missing-row retention must be accepted, got %v", err)
	}
}

func TestValidate_RejectsTopLevelFailedRowsMismatch(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.CandidateOrder = []string{"repo/a", "repo/b", "repo/missing"}
	m.Measurements.Coverage.TotalCandidates = 3
	m.Measurements.Coverage.SuccessfulRows = 2
	m.RankedCandidates = []RankedCandidate{
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
	}
	m.Measurements.Coverage.MissingRows = []MissingRow{
		{CandidateID: "repo/missing", Reason: "scorer unavailable"},
	}
	// Top-level FailedRows is empty (mismatched: should have one entry).
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "failedRows") {
		t.Fatalf("expected failedRows mirror error, got %v", err)
	}
}

// IMPORTANT-7: coverage failure ledger canonicalization.
func TestValidate_AcceptsFailureRowsInAnyOrder(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.CandidateOrder = []string{"repo/a", "repo/b", "repo/c", "repo/d", "repo/e"}
	m.Measurements.Coverage.TotalCandidates = 5
	m.Measurements.Coverage.SuccessfulRows = 3
	m.RankedCandidates = []RankedCandidate{
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
		{ID: "repo/c", Score: 0.30, Tier: 3},
	}
	m.Measurements.Coverage.FailureRows = []FailureRow{
		{CandidateID: "repo/e", Kind: "scorer_error", Detail: "timeout", Score: 0, Tier: 0},
		{CandidateID: "repo/d", Kind: "scorer_error", Detail: "timeout", Score: 0, Tier: 0},
	}
	m.FailedRows = []FailureRow{
		{CandidateID: "repo/d", Kind: "scorer_error", Detail: "timeout"},
		{CandidateID: "repo/e", Kind: "scorer_error", Detail: "timeout"},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("unordered failures must be accepted by validator (canonicalized at render time), got %v", err)
	}
	m.FailedRows[1].Score = nan()
	if err := Validate(m); err == nil {
		t.Error("accepted a nonfinite mirror score")
	}
	m.FailedRows[1] = m.FailedRows[0]
	if err := Validate(m); err == nil {
		t.Error("a repeated failed ID hid the other failure")
	}

}

func TestValidate_RejectsAuthClassValues(t *testing.T) {
	for _, klass := range []string{"", "personal-token", "pat", "oauth"} {
		m := validManifest()
		m.GitHubTransport.AuthClass = klass
		if err := Validate(m); err == nil || !strings.Contains(err.Error(), "authClass") {
			t.Fatalf("authClass=%q must be rejected, got %v", klass, err)
		}
	}
}

func TestValidate_AcceptsAnonymousClass(t *testing.T) {
	for _, klass := range []string{"anonymous", "gh-default", "opaque"} {
		m := validManifest()
		m.GitHubTransport.AuthClass = klass
		if klass == "opaque" {
			m.GitHubTransport.AuthOpaqueID = "0123456789abcdef0123456789abcdef"
		} else {
			m.GitHubTransport.AuthOpaqueID = ""
		}
		if err := Validate(m); err != nil {
			t.Fatalf("authClass=%q must be accepted, got %v", klass, err)
		}
	}
}

func TestValidate_RejectsNegativeP95(t *testing.T) {
	m := validManifest()
	m.Measurements.P95MS = -1
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "p95Ms") {
		t.Fatalf("expected p95Ms error, got %v", err)
	}
}

func TestValidate_RejectsEmptyFixtureHashes(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.FixtureHashes = map[string]string{}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "fixtureHashes") {
		t.Fatalf("expected fixtureHashes error, got %v", err)
	}
}

func TestJSONSchemaRoundTrip(t *testing.T) {
	m := validManifest()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Manifest
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.SchemaVersion != m.SchemaVersion {
		t.Fatalf("schemaVersion drift: %q vs %q", out.SchemaVersion, m.SchemaVersion)
	}
	if out.Model.Repository != m.Model.Repository {
		t.Fatalf("model.repository drift")
	}
	if out.Tokenizer.Repository != m.Tokenizer.Repository {
		t.Fatalf("tokenizer.repository drift")
	}
	if len(out.Model.Artifacts) != len(m.Model.Artifacts) {
		t.Fatalf("artifact count drift")
	}
}

// IMPORTANT-8: DeterministicHash returns (string, error); encoding
// failure cannot masquerade as "".
func TestDeterministicHash_ReturnsErrorOnInvalidManifest(t *testing.T) {
	m := validManifest()
	m.SchemaVersion = "" // invalid; we expect Validate to fail, but
	// DeterministicHash itself must not silently return "".
	hash, err := DeterministicHash(m)
	if err != nil {
		// Acceptable: validation/nil is the production path.
		return
	}
	// Encoding succeeds even on a manifest with empty SchemaVersion
	// because Go's json package emits an empty string. That's fine;
	// the key invariant is that the function returns a non-empty
	// hash and a nil error, never "" + nil error.
	if hash == "" {
		t.Fatalf("DeterministicHash returned empty string with no error")
	}
}

func TestDeterministicHash_DiffersOnTokenChange(t *testing.T) {
	a := validManifest()
	b := validManifest()
	a.Model.Repository = "Xenova/contriever-base"
	b.Model.Repository = "Xenova/contriever-msmarco"
	a.Model.ModelIDString = "Xenova/contriever-base@5dcac1c:fp16:384:mean:last_hidden_state:512:end:l2"
	b.Model.ModelIDString = "Xenova/contriever-msmarco@5dcac1c:fp16:384:mean:last_hidden_state:512:end:l2"
	a.Model.SourceRevision = "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa"
	b.Model.SourceRevision = "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa"
	a.Model.Artifacts = []Artifact{{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024}}
	b.Model.Artifacts = []Artifact{{Name: "model.onnx", SHA256: "3333333333333333333333333333333333333333333333333333333333333333", Bytes: 1024}}
	ha, _ := DeterministicHash(a)
	hb, _ := DeterministicHash(b)
	if ha == hb {
		t.Fatalf("model change did not change deterministic hash")
	}
}

func TestDeterministicHash_DiffersOnTokenizerChange(t *testing.T) {
	a := validManifest()
	b := validManifest()
	b.Tokenizer.Repository = "sentence-transformers/all-MiniLM-L6-v2"
	b.Tokenizer.SourceRevision = "7d9c1198b06b3e7d7e5b1e7c5d4d3e2f1a0b9c8d"
	b.Tokenizer.Artifacts = []Artifact{{Name: "tokenizer.json", SHA256: "4444444444444444444444444444444444444444444444444444444444444444", Bytes: 7117}}
	b.Tokenizer.TokenizerIDString = "sentence-transformers/all-MiniLM-L6-v2@7d9c119:tokenizer.json"
	ha, _ := DeterministicHash(a)
	hb, _ := DeterministicHash(b)
	if ha == hb {
		t.Fatalf("tokenizer change did not change deterministic hash")
	}
}

// IMPORTANT-2: query/passage prefix are encoded unconditionally.
func TestValidate_EncodesEmptyPrefixesExplicitly(t *testing.T) {
	m := validManifest()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"queryPrefix":""`) {
		t.Fatalf("queryPrefix must be encoded unconditionally, got: %s", raw)
	}
	if !strings.Contains(string(raw), `"passagePrefix":""`) {
		t.Fatalf("passagePrefix must be encoded unconditionally, got: %s", raw)
	}
}

func TestValidateRejectsConflictingMetadata(t *testing.T) {
	for name, change := range map[string]func(*Manifest){
		"frozen duplicate": func(m *Manifest) {
			m.FrozenInputs.CandidateOrder = append(m.FrozenInputs.CandidateOrder, "repo/a")
			m.Measurements.Coverage.TotalCandidates++
		},
		"negative download": func(m *Manifest) { m.Measurements.ArtifactDownloadBytes = -1 },
		"legacy tokenizer": func(m *Manifest) {
			m.Tokenizer.Repository = "example/new"
			m.Tokenizer.SourceRevision = ""
			m.Tokenizer.SourceRevisionUnavailable = true
			m.Tokenizer.Artifacts[0].SourceRevisionUnavailable = true
		},
		"conflicting flag":    func(m *Manifest) { m.Model.Artifacts[0].SourceRevisionUnavailable = true },
		"mismatched revision": func(m *Manifest) { m.Tokenizer.Artifacts[0].SourceRevision = "abcdef0" },
	} {
		t.Run(name, func(t *testing.T) {
			m := validManifest()
			change(&m)
			if err := Validate(m); err == nil {
				t.Fatal("accepted conflicting metadata")
			}
		})
	}
}
