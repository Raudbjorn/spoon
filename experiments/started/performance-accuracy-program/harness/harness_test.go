// harness_test.go exercises the deterministic manifest writer. The
// binding acceptance test for the real collection seam is in
// acceptance_test.go.
package harness

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/experiments/started/performance-accuracy-program/manifest"
)

// baseInputs returns a frozen input set used by every harness test.
func baseInputs() Inputs {
	return Inputs{
		ResearchSHA: "37f2b5c430a412b7ea9cb50d3560a2b84f8dc53e84a18817dae771056dde881f",
		GitHEAD:     "37c01acd03be78d67a5846410c40fc1a4af3fb15",
		DirtyPaths:  []string{},
		GoVersion:   "go1.26.2 linux/amd64",
		ModuleVersions: map[string]string{
			"github.com/svnbjrn/spoon": "new-research/37c01acd",
		},
		Model: manifest.ModelRecord{
			Repository:     "BAAI/bge-small-en-v1.5",
			SourceRevision: "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa",
			Artifacts:      []manifest.Artifact{{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1024}},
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
		Tokenizer: manifest.TokenizerRecord{
			Repository:        "Xenova/bert-base-uncased",
			SourceRevision:    "9c1655c1f54e5d4d3e5d3c1f54e5d4d3e5d3c1f5",
			Artifacts:         []manifest.Artifact{{Name: "tokenizer.json", SHA256: "2222222222222222222222222222222222222222222222222222222222222222", Bytes: 7117}},
			TokenizerIDString: "Xenova/bert-base-uncased@9c1655c:tokenizer.json",
		},
		Runtime: manifest.RuntimeRecord{
			HostOS: "linux", HostKernel: "7.1.3-273-tkg-bore",
			CPU: "AMD Ryzen 9 7900X3D", GPU: manifest.GPUArcA770,
			GoRuntime: "go1.26.2",
			BatchSize: 1, ColdStart: true, Concurrency: 1,
		},
		FrozenInputs: manifest.FrozenInputs{
			FixtureHashes:  map[string]string{"fixture.json": "3333333333333333333333333333333333333333333333333333333333333333"},
			CandidateOrder: []string{"repo/a", "repo/b", "repo/c"},
			Seed:           42,
		},
		GitHubTransport: manifest.GitHubTransport{
			APIVersion: "2022-11-28", AuthClass: "gh-default",
			EndpointFamily: manifest.EndpointREST, CacheState: manifest.CacheCold,
		},
		RankedCandidates: []RankedCandidate{
			{ID: "repo/a", Score: 0.91, Tier: 1},
			{ID: "repo/b", Score: 0.74, Tier: 2},
			{ID: "repo/c", Score: 0.30, Tier: 3},
		},
	}
}

func baseMeasurements() manifest.Measurements {
	return manifest.Measurements{
		WallTimeMS: 120000, P50MS: 25, P95MS: 80,
		PeakRSSMiB: 512, PeakVRAMMiB: 0,
		ArtifactDownloadBytes: 1024,
		Coverage:              manifest.Coverage{TotalCandidates: 3, SuccessfulRows: 3},
	}
}

func TestRender_AcceptsBaselineInputs(t *testing.T) {
	m, err := Render(baseInputs(), baseMeasurements())
	if err != nil {
		t.Fatalf("baseline render failed: %v", err)
	}
	if m.SchemaVersion != manifest.SchemaVersion {
		t.Fatalf("schema version drift")
	}
}

func TestRender_RejectsAuthOpaqueIDCredentialLeak(t *testing.T) {
	in := baseInputs()
	in.GitHubTransport.AuthClass = "opaque"
	in.GitHubTransport.AuthOpaqueID = "[github_token_redacted]"
	if _, err := Render(in, baseMeasurements()); err == nil {
		t.Fatal("expected credential-leak rejection")
	}
}

func TestRender_RankingsSortedByScoreThenID(t *testing.T) {
	in := baseInputs()
	in.RankedCandidates = []RankedCandidate{
		{ID: "repo/c", Score: 0.30, Tier: 3},
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
	}
	r, err := Render(in, baseMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	got := []string{r.RankedCandidates[0].ID, r.RankedCandidates[1].ID, r.RankedCandidates[2].ID}
	want := []string{"repo/a", "repo/b", "repo/c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranking order: got %v want %v", got, want)
	}
}

// IMPORTANT-MINOR: equal scores break ties by ID via Render's
// canonical sort. The test exercises the production code path.
func TestRender_EqualScoresBreakByIDViaRender(t *testing.T) {
	in := baseInputs()
	in.RankedCandidates = []RankedCandidate{
		{ID: "repo/c", Score: 0.50, Tier: 1},
		{ID: "repo/a", Score: 0.50, Tier: 1},
		{ID: "repo/b", Score: 0.50, Tier: 1},
	}
	r, err := Render(in, baseMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	got := []string{r.RankedCandidates[0].ID, r.RankedCandidates[1].ID, r.RankedCandidates[2].ID}
	want := []string{"repo/a", "repo/b", "repo/c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tie-break: got %v want %v", got, want)
	}
}

// IMPORTANT-7: failures in arrival order produce the same hash as
// failures in sorted order.
func TestRender_CoverageFailureLedgerCanonicalized(t *testing.T) {
	in := baseInputs()
	in.FrozenInputs.CandidateOrder = []string{"repo/a", "repo/b", "repo/c", "repo/d", "repo/e"}
	in.RankedCandidates = []RankedCandidate{
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
		{ID: "repo/c", Score: 0.30, Tier: 3},
	}
	m1 := baseMeasurements()
	m1.Coverage.TotalCandidates = 5
	m1.Coverage.SuccessfulRows = 3
	m1.Coverage.FailureRows = []manifest.FailureRow{
		{CandidateID: "repo/e", Kind: "scorer_error", Detail: "timeout", Tier: 0},
		{CandidateID: "repo/d", Kind: "scorer_error", Detail: "timeout", Tier: 0},
	}
	m2 := baseMeasurements()
	m2.Coverage.TotalCandidates = 5
	m2.Coverage.SuccessfulRows = 3
	m2.Coverage.FailureRows = []manifest.FailureRow{
		{CandidateID: "repo/d", Kind: "scorer_error", Detail: "timeout", Tier: 0},
		{CandidateID: "repo/e", Kind: "scorer_error", Detail: "timeout", Tier: 0},
	}
	r1, err := Render(in, m1)
	if err != nil {
		t.Fatalf("render 1: %v", err)
	}
	r2, err := Render(in, m2)
	if err != nil {
		t.Fatalf("render 2: %v", err)
	}
	h1, err := DeterministicHash(r1)
	if err != nil {
		t.Fatalf("hash 1: %v", err)
	}
	h2, err := DeterministicHash(r2)
	if err != nil {
		t.Fatalf("hash 2: %v", err)
	}
	if h1 != h2 {
		t.Fatalf("coverage failure order changed the deterministic hash: %s vs %s", h1, h2)
	}
}

// IMPORTANT-5: missing rows must surface in top-level FailedRows.
func TestRender_RetainsMissingRowsInTopLevel(t *testing.T) {
	in := baseInputs()
	in.FrozenInputs.CandidateOrder = []string{"repo/a", "repo/b", "repo/missing"}
	in.RankedCandidates = []RankedCandidate{
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
	}
	m := baseMeasurements()
	m.Coverage.TotalCandidates = 3
	m.Coverage.SuccessfulRows = 2
	m.Coverage.MissingRows = []manifest.MissingRow{
		{CandidateID: "repo/missing", Reason: "scorer unavailable"},
	}
	r, err := Render(in, m)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(r.FailedRows) != 1 {
		t.Fatalf("top-level FailedRows: got %d, want 1", len(r.FailedRows))
	}
	if r.FailedRows[0].CandidateID != "repo/missing" {
		t.Fatalf("top-level row mismatch: %+v", r.FailedRows[0])
	}
	if r.FailedRows[0].Kind != "missing" {
		t.Fatalf("kind: got %q, want %q", r.FailedRows[0].Kind, "missing")
	}
}

func TestRender_NilDirtyPathsRejected(t *testing.T) {
	in := baseInputs()
	in.DirtyPaths = nil
	if _, err := Render(in, baseMeasurements()); err == nil {
		t.Fatal("expected nil dirtyPaths rejection")
	}
}

func TestRender_EmptyDirtyPathsAccepted(t *testing.T) {
	in := baseInputs()
	in.DirtyPaths = []string{}
	r, err := Render(in, baseMeasurements())
	if err != nil {
		t.Fatalf("empty dirtyPaths must be accepted: %v", err)
	}
	if r.Provenance.DirtyPaths == nil {
		t.Fatal("empty dirtyPaths must remain non-nil after render")
	}
}

func TestRender_MissingGoVersionRejected(t *testing.T) {
	in := baseInputs()
	in.GoVersion = ""
	if _, err := Render(in, baseMeasurements()); err == nil {
		t.Fatal("expected missing GoVersion rejection")
	}
}

func TestRender_MissingModuleVersionsRejected(t *testing.T) {
	in := baseInputs()
	in.ModuleVersions = nil
	if _, err := Render(in, baseMeasurements()); err == nil {
		t.Fatal("expected nil ModuleVersions rejection")
	}
}

func TestRender_ModuleVersionsOrderingDeterministic(t *testing.T) {
	a := baseInputs()
	a.ModuleVersions = map[string]string{
		"github.com/svnbjrn/spoon":         "new-research/37c01acd",
		"github.com/anush008/fastembed-go": "v1.0.0",
	}
	b := baseInputs()
	b.ModuleVersions = map[string]string{
		"github.com/anush008/fastembed-go": "v1.0.0",
		"github.com/svnbjrn/spoon":         "new-research/37c01acd",
	}
	ra, _ := Render(a, baseMeasurements())
	rb, _ := Render(b, baseMeasurements())
	ha, _ := DeterministicHash(ra)
	hb, _ := DeterministicHash(rb)
	if ha != hb {
		t.Fatalf("module-version map order changed the hash: %s vs %s", ha, hb)
	}
}

func TestRender_NondeterministicSubsetIgnoresTimings(t *testing.T) {
	in := baseInputs()
	a := baseMeasurements()
	b := baseMeasurements()
	b.WallTimeMS = 999_999
	b.P50MS = 33
	b.P95MS = 99
	b.PeakRSSMiB = 4096
	b.PeakVRAMMiB = 2048
	ra, _ := Render(in, a)
	rb, _ := Render(in, b)
	ha, _ := DeterministicHash(ra)
	hb, _ := DeterministicHash(rb)
	if ha != hb {
		t.Fatalf("timing fields leaked into DeterministicHash")
	}
}

func TestRender_RejectsNaNScore(t *testing.T) {
	in := baseInputs()
	in.RankedCandidates[0].Score = math.NaN()
	if _, err := Render(in, baseMeasurements()); err == nil {
		t.Fatal("expected NaN score rejection")
	}
}

func TestRender_CanonicalJSONStable(t *testing.T) {
	in := baseInputs()
	r, err := Render(in, baseMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	a, _ := MarshalCanonical(r)
	b, _ := MarshalCanonical(r)
	if a != b {
		t.Fatalf("canonical encoding drifted")
	}
	if strings.Contains(a, "\n") || strings.Contains(a, "  ") {
		t.Fatalf("canonical JSON must be single-line, got %q", a)
	}
}

func TestWrite_Atomic(t *testing.T) {
	in := baseInputs()
	dir := t.TempDir()
	path, err := Write(dir, "manifest.json", in, baseMeasurements())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	raw, err := ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var got manifest.Manifest
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.SchemaVersion != manifest.SchemaVersion {
		t.Fatal("written manifest missing schemaVersion")
	}
}

func TestRenderPreservesCallerOrder(t *testing.T) {
	in, m := baseInputs(), baseMeasurements()
	in.FrozenInputs.CandidateOrder = append(in.FrozenInputs.CandidateOrder, "z", "x", "w", "v")
	m.Coverage.TotalCandidates += 4
	m.Coverage.FailureRows = []manifest.FailureRow{{CandidateID: "z"}, {CandidateID: "x"}}
	m.Coverage.MissingRows = []manifest.MissingRow{{CandidateID: "w"}, {CandidateID: "v"}}
	if _, err := Render(in, m); err != nil {
		t.Fatal(err)
	}
	if m.Coverage.FailureRows[0].CandidateID != "z" || m.Coverage.MissingRows[0].CandidateID != "w" {
		t.Fatal("Render reordered caller ledgers")
	}
}

func TestEmptyLedgersAreCanonical(t *testing.T) {
	m := baseMeasurements()
	m.Coverage.FailureRows = nil
	m.Coverage.MissingRows = nil
	a, err := Render(baseInputs(), m)
	if err != nil {
		t.Fatal(err)
	}
	if a.Measurements.Coverage.FailureRows == nil || a.Measurements.Coverage.MissingRows == nil {
		t.Fatal("empty ledgers must encode as arrays")
	}
	b := a
	b.Measurements.Coverage.FailureRows = nil
	b.Measurements.Coverage.MissingRows = nil
	for _, encode := range []func(manifest.Manifest) (string, error){MarshalCanonical, DeterministicHash} {
		x, err := encode(a)
		if err != nil {
			t.Fatal(err)
		}
		if y, err := encode(b); err != nil || x != y {
			t.Errorf("nil and empty ledgers differ: %v", err)
		}
	}
}
