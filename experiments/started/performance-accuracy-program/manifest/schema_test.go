// schema_test.go verifies the run-manifest schema validator. These tests
// drive the W0.1 acceptance criteria: required provenance, immutable
// upstream revision enforcement for new artifacts, credential-derived
// auth identity rejection, and failure-row retention.
//
// Tests are written before implementation (RED phase).
package manifest

import (
	"encoding/json"
	"strings"
	"testing"
)

// validManifest returns a baseline manifest that passes every validator.
// Individual tests mutate one field at a time to assert the specific failure.
func validManifest() Manifest {
	return Manifest{
		SchemaVersion: "w0.1/v1",
		Provenance: Provenance{
			ResearchSHA:    "37f2b5c430a412b7ea9cb50d3560a2b84f8dc53e84a18817dae771056dde881f",
			GitHEAD:        "37c01acd03be78d67a5846410c40fc1a4af3fb15",
			DirtyPaths:     []string{},
			GoVersion:      "go1.26.2 linux/amd64",
			ModuleVersions: map[string]string{"github.com/svnbjrn/spoon": "new-research/37c01acd"},
		},
		Model: ModelRecord{
			Repository:     "BAAI/bge-small-en-v1.5",
			SourceRevision: "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa",
			Artifacts: []Artifact{
				{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1048576},
				{Name: "tokenizer.json", SHA256: "2222222222222222222222222222222222222222222222222222222222222222", Bytes: 7117},
			},
			Dimension:     384,
			Precision:     "fp16",
			OutputTensor:  "last_hidden_state",
			OutputRank:    3,
			Normalization: "l2",
			QueryPrefix:   "",
			PassagePrefix: "",
			MaxTokens:     512,
			Truncation:    "end",
			PoolContract:  "mean",
			ModelIDString: "BAAI/bge-small-en-v1.5@5dcac1c:fp16:384:mean:last_hidden_state:512:end:l2",
		},
		Runtime: RuntimeRecord{
			HostOS:        "linux",
			HostKernel:    "7.1.3-273-tkg-bore",
			CPU:           "AMD Ryzen 9 7900X3D",
			GPU:           "Intel Arc A770",
			GoRuntime:     "go1.26.2",
			PythonRuntime: "",
			BatchSize:     1,
			ColdStart:     true,
			Concurrency:   1,
		},
		FrozenInputs: FrozenInputs{
			FixtureHashes:  map[string]string{"judgments_bubbletea.json": "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"},
			CandidateOrder: []string{"repo/a", "repo/b", "repo/c"},
			Seed:           42,
		},
		GitHubTransport: GitHubTransport{
			APIVersion:     "2022-11-28",
			AuthClass:      "gh-default",
			AuthOpaqueID:   "",
			EndpointFamily: "rest",
			CacheState:     "cold",
		},
		Measurements: Measurements{
			WallTimeMS:            120000,
			P50MS:                 25,
			P95MS:                 80,
			PeakRSSMiB:            512,
			PeakVRAMMiB:           0,
			ArtifactDownloadBytes: 1048576,
			Coverage: Coverage{
				TotalCandidates: 3,
				SuccessfulRows:  3,
				MissingRows:     []MissingRow{},
				FailureRows:     []FailureRow{},
			},
		},
		FailedRows: []FailureRow{},
	}
}

// TestValidate_AcceptsBaselineBaselineManifest is the GREEN target: a fully
// populated baseline manifest passes the validator.
func TestValidate_AcceptsBaselineManifest(t *testing.T) {
	m := validManifest()
	if err := Validate(m); err != nil {
		t.Fatalf("expected baseline manifest valid, got: %v", err)
	}
}

// TestValidate_RejectsUnknownSchemaVersion enforces the schema-version gate.
func TestValidate_RejectsUnknownSchemaVersion(t *testing.T) {
	m := validManifest()
	m.SchemaVersion = "w0.1/v0"
	err := Validate(m)
	if err == nil {
		t.Fatal("expected error for unknown schema version")
	}
	if !strings.Contains(err.Error(), "schemaVersion") {
		t.Fatalf("expected error to mention schemaVersion, got: %v", err)
	}
}

// TestValidate_RejectsMissingResearchSHA requires the pinned research SHA.
func TestValidate_RejectsMissingResearchSHA(t *testing.T) {
	m := validManifest()
	m.Provenance.ResearchSHA = ""
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "researchSha") {
		t.Fatalf("expected researchSha required, got: %v", err)
	}
}

// TestValidate_RejectsBadResearchSHALength requires 64-char lowercase hex.
func TestValidate_RejectsBadResearchSHALength(t *testing.T) {
	m := validManifest()
	m.Provenance.ResearchSHA = "not-a-sha"
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "researchSha") {
		t.Fatalf("expected researchSha length error, got: %v", err)
	}
}

// TestValidate_RejectsMissingGitHEAD requires the pinned commit hash.
func TestValidate_RejectsMissingGitHEAD(t *testing.T) {
	m := validManifest()
	m.Provenance.GitHEAD = ""
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "gitHead") {
		t.Fatalf("expected gitHead required, got: %v", err)
	}
}

// TestValidate_RejectsDirtyPathsWithoutInventory forces an explicit empty list
// (not a missing field) so reviewers can distinguish "no dirty paths" from
// "the author forgot to capture the working tree state".
func TestValidate_RejectsDirtyPathsMissingField(t *testing.T) {
	m := validManifest()
	m.Provenance.DirtyPaths = nil // simulates omission vs. explicit []
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "dirtyPaths") {
		t.Fatalf("expected dirtyPaths required, got: %v", err)
	}
}

// TestValidate_RejectsModelWithoutImmutableRevision enforces the W0.1 rule
// that every newly acquired artifact requires an upstream revision.
func TestValidate_RejectsModelWithoutImmutableRevision(t *testing.T) {
	m := validManifest()
	m.Model.SourceRevision = ""
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "sourceRevision") {
		t.Fatalf("expected sourceRevision required, got: %v", err)
	}
}

// TestValidate_AllowsLegacyArtifactWithSourceRevisionUnavailable documents the
// W0.1 carve-out: legacy BGE/OpenVINO artifacts carry every present SHA-256
// and a `sourceRevisionUnavailable: true` flag in lieu of a real revision.
func TestValidate_AllowsLegacyArtifactWithSourceRevisionUnavailable(t *testing.T) {
	m := validManifest()
	m.Model.SourceRevisionUnavailable = true
	m.Model.SourceRevision = ""
	m.Model.LegacyIdentity = "BGE-small-2024Q1"
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1048576, SourceRevisionUnavailable: true},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("legacy baseline must be accepted, got: %v", err)
	}
}

// TestValidate_RejectsNewArtifactWithoutImmutableRevision ensures that once
// an artifact is acquired fresh (no sourceRevisionUnavailable flag), the
// source revision must be populated.
func TestValidate_RejectsNewArtifactWithoutImmutableRevision(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1048576, SourceRevisionUnavailable: false},
	}
	m.Model.SourceRevisionUnavailable = false
	// SourceRevision is set in validManifest(); clear it to simulate the gap.
	m.Model.SourceRevision = ""
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "sourceRevision") {
		t.Fatalf("expected new artifact to require sourceRevision, got: %v", err)
	}
}

// TestValidate_RejectsAuthOpaqueIDCollision requires an opaque ID to encode
// no token/login content.
func TestValidate_RejectsAuthOpaqueIDCredentialLeak(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.AuthClass = "opaque"
	// 32-char opaque ID that looks like a gh token prefix.
	m.GitHubTransport.AuthOpaqueID = "ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "authOpaqueId") {
		t.Fatalf("expected credential-leak rejection, got: %v", err)
	}
}

// TestValidate_RejectsAuthOpaqueIDLoginLeak forbids GitHub usernames inside
// the opaque ID.
func TestValidate_RejectsAuthOpaqueIDLoginLeak(t *testing.T) {
	m := validManifest()
	m.GitHubTransport.AuthClass = "opaque"
	m.GitHubTransport.AuthOpaqueID = "01HXYZ-svnbjrn-stable-slot-1"
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "authOpaqueId") {
		t.Fatalf("expected login-leak rejection, got: %v", err)
	}
}

// TestValidate_RejectsAnonymousClassWithoutOpaqueID enforces that the
// `anonymous` class must keep the opaque ID empty.
func TestValidate_RejectsAuthClassValues(t *testing.T) {
	for _, klass := range []string{"", "personal-token", "pat", "oauth"} {
		m := validManifest()
		m.GitHubTransport.AuthClass = klass
		err := Validate(m)
		if err == nil || !strings.Contains(err.Error(), "authClass") {
			t.Fatalf("authClass=%q must be rejected, got: %v", klass, err)
		}
	}
}

// TestValidate_AcceptsAnonymousClass enforces the three legal values.
func TestValidate_AcceptsAnonymousClass(t *testing.T) {
	for _, klass := range []string{"anonymous", "gh-default", "opaque"} {
		m := validManifest()
		m.GitHubTransport.AuthClass = klass
		if klass == "opaque" {
			// 16-byte hex = 32 chars; no token or login pattern.
			m.GitHubTransport.AuthOpaqueID = "0123456789abcdef0123456789abcdef"
		} else {
			m.GitHubTransport.AuthOpaqueID = ""
		}
		if err := Validate(m); err != nil {
			t.Fatalf("authClass=%q must be accepted, got: %v", klass, err)
		}
	}
}

// TestValidate_RejectsArtifactSHA256Length enforces 64-char lowercase hex.
func TestValidate_RejectsArtifactSHA256Length(t *testing.T) {
	m := validManifest()
	m.Model.Artifacts[0].SHA256 = "abc"
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("expected sha256 length error, got: %v", err)
	}
}

// TestValidate_RejectsMissingFailureRow is the load-bearing test for the
// "any missing candidate output counts as a failure" rule. If a row was
// dropped from FailedRows, the validator must reject the manifest.
func TestValidate_RejectsMissingFailureRow(t *testing.T) {
	m := validManifest()
	m.Measurements.Coverage.TotalCandidates = 4
	m.Measurements.Coverage.SuccessfulRows = 3
	m.Measurements.Coverage.FailureRows = []FailureRow{} // wiped!
	m.FailedRows = []FailureRow{}
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "coverage") {
		t.Fatalf("expected coverage/failure retention error, got: %v", err)
	}
}

// TestValidate_AcceptsRetainedFailureRows confirms that legitimate failures
// surface in both Coverage.FailureRows and the top-level FailedRows.
func TestValidate_AcceptsRetainedFailureRows(t *testing.T) {
	m := validManifest()
	m.Measurements.Coverage.TotalCandidates = 4
	m.Measurements.Coverage.SuccessfulRows = 3
	m.Measurements.Coverage.FailureRows = []FailureRow{
		{CandidateID: "repo/d", Kind: "embedding_timeout", Detail: "5s timeout exceeded"},
	}
	m.FailedRows = m.Measurements.Coverage.FailureRows
	if err := Validate(m); err != nil {
		t.Fatalf("expected retained failure rows to be accepted, got: %v", err)
	}
}

// TestValidate_RejectsNegativeP95 enforces sanity ranges on measurements.
func TestValidate_RejectsNegativeP95(t *testing.T) {
	m := validManifest()
	m.Measurements.P95MS = -1
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "p95Ms") {
		t.Fatalf("expected p95Ms to be non-negative, got: %v", err)
	}
}

// TestValidate_RejectsEmptyFixtureHashes forces every frozen input fixture
// to carry a SHA-256.
func TestValidate_RejectsEmptyFixtureHashes(t *testing.T) {
	m := validManifest()
	m.FrozenInputs.FixtureHashes = map[string]string{}
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "fixtureHashes") {
		t.Fatalf("expected fixtureHashes required, got: %v", err)
	}
}

// TestJSONSchemaRoundTrip ensures the manifest serializes back to the
// identical JSON structure when round-tripped through encoding/json.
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
	if len(out.Model.Artifacts) != len(m.Model.Artifacts) {
		t.Fatalf("artifact count drift: %d vs %d", len(out.Model.Artifacts), len(m.Model.Artifacts))
	}
	if out.FrozenInputs.Seed != m.FrozenInputs.Seed {
		t.Fatalf("seed drift: %d vs %d", out.FrozenInputs.Seed, m.FrozenInputs.Seed)
	}
}

// TestUnmarshal_MissingRequiredFieldRejected ensures that a JSON
// document missing a required field (researchSha) cannot be silently
// admitted. The test decodes to a generic map, deletes the key,
// re-encodes, and then validates.
func TestUnmarshal_MissingRequiredFieldRejected(t *testing.T) {
	m := validManifest()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	prov, ok := doc["provenance"].(map[string]any)
	if !ok {
		t.Fatal("provenance not an object")
	}
	if _, had := prov["researchSha"]; !had {
		t.Fatal("researchSha missing before deletion — fixture bug")
	}
	delete(prov, "researchSha")
	stripped, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("re-marshal: %v", err)
	}
	var out Manifest
	if err := json.Unmarshal(stripped, &out); err != nil {
		t.Fatalf("unmarshal stripped: %v", err)
	}
	if err := Validate(out); err == nil || !strings.Contains(err.Error(), "researchSha") {
		t.Fatalf("expected researchSha required after unmarshal, got: %v", err)
	}
}

// TestUnmarshal_PreservesSourceRevisionUnavailableFlag pins the JSON
// round-trip of the legacy-artifact exemption field.
func TestUnmarshal_PreservesSourceRevisionUnavailableFlag(t *testing.T) {
	m := validManifest()
	m.Model.SourceRevisionUnavailable = true
	m.Model.SourceRevision = ""
	m.Model.LegacyIdentity = "BGE-small-2024Q1"
	m.Model.Artifacts = []Artifact{
		{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1048576, SourceRevisionUnavailable: true},
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Manifest
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !out.Model.SourceRevisionUnavailable {
		t.Fatal("sourceRevisionUnavailable flag lost in JSON round-trip")
	}
	if err := Validate(out); err != nil {
		t.Fatalf("legacy artifact must validate after round-trip, got: %v", err)
	}
}
