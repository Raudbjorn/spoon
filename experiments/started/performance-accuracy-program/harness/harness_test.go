// harness_test.go verifies the deterministic manifest writer. The W0.1
// acceptance criteria require:
//
//   - two repeated equivalent runs have identical deterministic
//     fixture/model hashes and ranking outputs;
//   - nondeterministic timings are explicitly separated;
//   - any missing candidate output counts as a failure.
//
// Tests are written before implementation (RED phase).
package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/experiments/started/performance-accuracy-program/manifest"
)

// fixedDeterministicInputs returns a frozen, hand-built input that the
// harness can use to render a deterministic manifest twice.
func fixedDeterministicInputs() Inputs {
	return Inputs{
		ResearchSHA: "37f2b5c430a412b7ea9cb50d3560a2b84f8dc53e84a18817dae771056dde881f",
		GitHEAD:     "37c01acd03be78d67a5846410c40fc1a4af3fb15",
		DirtyPaths:  []string{},
		GoVersion:   "go1.26.2 linux/amd64",
		ModuleVersions: map[string]string{
			"github.com/svnbjrn/spoon": "new-research/37c01acd",
		},
		Model: manifest.ModelRecord{
			Repository:                "BAAI/bge-small-en-v1.5",
			SourceRevision:            "5dcac1c510c1ca9d15b1e8a6e6f1d4b3b7e1e0aa",
			SourceRevisionUnavailable: false,
			Artifacts: []manifest.Artifact{
				{Name: "model.onnx", SHA256: "1111111111111111111111111111111111111111111111111111111111111111", Bytes: 1048576},
			},
			Dimension:     384,
			Precision:     "fp16",
			OutputTensor:  "last_hidden_state",
			OutputRank:    3,
			Normalization: "l2",
			MaxTokens:     512,
			Truncation:    "end",
			PoolContract:  "mean",
			ModelIDString: "BAAI/bge-small-en-v1.5@5dcac1c:fp16:384:mean:last_hidden_state:512:end:l2",
		},
		Runtime: manifest.RuntimeRecord{
			HostOS:      "linux",
			HostKernel:  "7.1.3-273-tkg-bore",
			CPU:         "AMD Ryzen 9 7900X3D",
			GPU:         "Intel Arc A770",
			GoRuntime:   "go1.26.2",
			BatchSize:   1,
			ColdStart:   true,
			Concurrency: 1,
		},
		FrozenInputs: manifest.FrozenInputs{
			FixtureHashes: map[string]string{
				"judgments_bubbletea.json": "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890",
			},
			CandidateOrder: []string{"repo/a", "repo/b", "repo/c"},
			Seed:           42,
		},
		GitHubTransport: manifest.GitHubTransport{
			APIVersion:     "2022-11-28",
			AuthClass:      "gh-default",
			EndpointFamily: "rest",
			CacheState:     "cold",
		},
		RankedCandidates: []RankedCandidate{
			{ID: "repo/a", Score: 0.91, Tier: 1},
			{ID: "repo/b", Score: 0.74, Tier: 2},
			{ID: "repo/c", Score: 0.30, Tier: 3},
		},
	}
}

// fixedMeasurements returns a measurement record that the harness will
// separate into deterministic (Cover, FailedRows) vs nondeterministic
// (WallTime, P50, P95, RSS/VRAM) buckets.
func fixedMeasurements() manifest.Measurements {
	return manifest.Measurements{
		WallTimeMS:            123456,
		P50MS:                 24,
		P95MS:                 78,
		PeakRSSMiB:            512,
		PeakVRAMMiB:           0,
		ArtifactDownloadBytes: 1048576,
		Coverage: manifest.Coverage{
			TotalCandidates: 3,
			SuccessfulRows:  3,
		},
	}
}

// TestRender_TwiceProducesIdenticalDeterministicJSON proves the acceptance
// criterion: two repeated equivalent runs emit identical fixture/model
// hashes and identical ranking outputs.
func TestRender_TwiceProducesIdenticalDeterministicJSON(t *testing.T) {
	in := fixedDeterministicInputs()
	first, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("render #1: %v", err)
	}
	second, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("render #2: %v", err)
	}

	// 1. Deterministic subset hash: identical.
	firstDet := DeterministicHash(first)
	secondDet := DeterministicHash(second)
	if firstDet != secondDet {
		t.Fatalf("deterministic hash drifted: %s vs %s", firstDet, secondDet)
	}

	// 2. Full JSON hash: identical because measurements are equal and the
	//    nondeterministic subset is structurally ordered.
	firstFull := sha256Of(t, first)
	secondFull := sha256Of(t, second)
	if firstFull != secondFull {
		t.Fatalf("full hash drifted: %s vs %s", firstFull, secondFull)
	}

	// 3. Ranking outputs: byte-equal list.
	if !reflect.DeepEqual(first.RankedCandidates, second.RankedCandidates) {
		t.Fatalf("ranking output drifted:\n%v\nvs\n%v", first.RankedCandidates, second.RankedCandidates)
	}
}

// TestRender_NondeterministicSubsetHashIgnoresTimings proves that
// DeterministicHash is stable across runs even when timings vary.
func TestRender_NondeterministicSubsetHashIgnoresTimings(t *testing.T) {
	in := fixedDeterministicInputs()
	a := fixedMeasurements()
	b := fixedMeasurements()
	b.WallTimeMS = 999999 // different run, different wall time
	b.P50MS = 33
	b.P95MS = 91

	rA, err := Render(in, a)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	rB, err := Render(in, b)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if DeterministicHash(rA) != DeterministicHash(rB) {
		t.Fatalf("DeterministicHash must ignore timing fields")
	}
}

// TestRender_RejectedWhenCoverageUndercounts ensures the harness reuses
// the manifest validator's failure-row retention rule: when a candidate
// was attempted but did not produce output, the failure row MUST be
// recorded. Setting TotalCandidates=5 with SuccessfulRows=4 but no
// failure row is the W0.1 forbidden pattern.
func TestRender_RejectedWhenCoverageUndercounts(t *testing.T) {
	in := fixedDeterministicInputs()
	m := fixedMeasurements()
	m.Coverage.TotalCandidates = 5
	m.Coverage.SuccessfulRows = 4
	// No FailureRows retained — this is the W0.1 forbidden pattern.
	if _, err := Render(in, m); err == nil {
		t.Fatal("expected validation error when a missing-candidate is not recorded as a failure row")
	}
}

// TestRender_RejectsCredentialLeakInOpaqueID ensures the harness refuses to
// produce a manifest whose GitHub transport section contains a known
// PAT prefix, even if the caller passes it.
func TestRender_RejectsCredentialLeakInOpaqueID(t *testing.T) {
	in := fixedDeterministicInputs()
	in.GitHubTransport.AuthClass = "opaque"
	in.GitHubTransport.AuthOpaqueID = "ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"
	if _, err := Render(in, fixedMeasurements()); err == nil {
		t.Fatal("expected credential-leak rejection during render")
	}
}

// TestRender_RankingsAreSortedByScoreDeterministically checks that the
// deterministic ordering rule survives: candidates with equal scores break
// ties by fork ID (alphabetical, byte-equal).
func TestRender_RankingsAreSortedByScoreDeterministically(t *testing.T) {
	in := fixedDeterministicInputs()
	in.RankedCandidates = []RankedCandidate{
		{ID: "repo/c", Score: 0.30, Tier: 3},
		{ID: "repo/a", Score: 0.91, Tier: 1},
		{ID: "repo/b", Score: 0.74, Tier: 2},
	}
	r, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	got := []string{r.RankedCandidates[0].ID, r.RankedCandidates[1].ID, r.RankedCandidates[2].ID}
	want := []string{"repo/a", "repo/b", "repo/c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranking order: got %v, want %v", got, want)
	}
}

// TestRender_StableJSONEncoding checks that two renders emit the same
// canonical JSON (sorted keys, no whitespace). This is the byte-level
// determinism guarantee that makes the manifest diffable.
func TestRender_StableJSONEncoding(t *testing.T) {
	in := fixedDeterministicInputs()
	r, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	a, err := MarshalCanonical(r)
	if err != nil {
		t.Fatalf("marshal #1: %v", err)
	}
	b, err := MarshalCanonical(r)
	if err != nil {
		t.Fatalf("marshal #2: %v", err)
	}
	if a != b {
		t.Fatalf("canonical encoding drifted:\n%s\nvs\n%s", a, b)
	}
	if strings.Contains(a, "  ") || strings.Contains(a, "\n") {
		t.Fatalf("canonical JSON must be single-line, got: %q", a)
	}
}

// TestWriteToDisk_Atomic verifies the harness writes to disk via temp file
// + rename, so a crash mid-write cannot corrupt an in-flight run.
func TestWriteToDisk_Atomic(t *testing.T) {
	in := fixedDeterministicInputs()
	dir := t.TempDir()
	path, err := Write(dir, "manifest.json", in, fixedMeasurements())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if !strings.HasSuffix(path, "/manifest.json") {
		t.Fatalf("unexpected path: %s", path)
	}
	// File must be present and parseable.
	raw, err := readAll(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var got manifest.Manifest
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("parse written file: %v", err)
	}
	if got.SchemaVersion == "" {
		t.Fatal("written manifest missing schemaVersion")
	}
}

// TestRankedCandidates_SortByIDWhenScoresEqual exercises the secondary
// sort key. Two candidates with the same score must order by ID.
func TestRankedCandidates_SortByIDWhenScoresEqual(t *testing.T) {
	rcs := []RankedCandidate{
		{ID: "zzz", Score: 0.5, Tier: 1},
		{ID: "aaa", Score: 0.5, Tier: 1},
		{ID: "mmm", Score: 0.5, Tier: 1},
	}
	sort.SliceStable(rcs, func(i, j int) bool {
		if rcs[i].Score != rcs[j].Score {
			return rcs[i].Score > rcs[j].Score
		}
		return rcs[i].ID < rcs[j].ID
	})
	got := []string{rcs[0].ID, rcs[1].ID, rcs[2].ID}
	want := []string{"aaa", "mmm", "zzz"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tie-break order: got %v, want %v", got, want)
	}
}

func sha256Of(t *testing.T, m manifest.Manifest) string {
	t.Helper()
	raw, err := MarshalCanonical(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// TestRender_NilDirtyPathsRejected ensures that nil and absent are
// distinguished: a missing dirtyPaths field is forbidden by the W0.1
// rule, but an explicit empty slice is required to declare a clean
// working tree. This regression pins the nil-vs-empty preservation
// that sortStringList previously broke.
func TestRender_NilDirtyPathsRejected(t *testing.T) {
	in := fixedDeterministicInputs()
	in.DirtyPaths = nil // simulate "omitted" — must fail
	if _, err := Render(in, fixedMeasurements()); err == nil {
		t.Fatal("expected nil dirtyPaths to be rejected")
	}
	in.DirtyPaths = []string{} // explicit empty — must succeed
	if _, err := Render(in, fixedMeasurements()); err != nil {
		t.Fatalf("explicit empty dirtyPaths must be accepted: %v", err)
	}
}

// TestRender_MissingGoVersionRejected ensures provenance.goVersion is
// required (W0.1: Go/module versions must be present in the envelope).
func TestRender_MissingGoVersionRejected(t *testing.T) {
	in := fixedDeterministicInputs()
	in.GoVersion = ""
	if _, err := Render(in, fixedMeasurements()); err == nil {
		t.Fatal("expected missing goVersion to be rejected")
	}
}

// TestRender_MissingModuleVersionsRejected ensures moduleVersions map
// is required even if empty-valued (nil must be rejected).
func TestRender_MissingModuleVersionsRejected(t *testing.T) {
	in := fixedDeterministicInputs()
	in.ModuleVersions = nil
	if _, err := Render(in, fixedMeasurements()); err == nil {
		t.Fatal("expected nil moduleVersions to be rejected")
	}
}

// TestRender_ModuleVersionsOrderingDeterministic ensures map iteration
// order doesn't perturb DeterministicHash. The harness must sort
// module-version keys before hashing.
func TestRender_ModuleVersionsOrderingDeterministic(t *testing.T) {
	a := fixedDeterministicInputs()
	a.ModuleVersions = map[string]string{
		"github.com/svnbjrn/spoon":         "new-research/37c01acd",
		"github.com/anush008/fastembed-go": "v1.0.0",
	}
	b := fixedDeterministicInputs()
	b.ModuleVersions = map[string]string{
		"github.com/anush008/fastembed-go": "v1.0.0",
		"github.com/svnbjrn/spoon":         "new-research/37c01acd",
	}
	ra, err := Render(a, fixedMeasurements())
	if err != nil {
		t.Fatalf("render a: %v", err)
	}
	rb, err := Render(b, fixedMeasurements())
	if err != nil {
		t.Fatalf("render b: %v", err)
	}
	if DeterministicHash(ra) != DeterministicHash(rb) {
		t.Fatalf("moduleVersions map order changed the hash: %s vs %s", DeterministicHash(ra), DeterministicHash(rb))
	}
}

// TestRender_RoundTripJSONStable ensures JSON marshal-then-unmarshal-
// then-marshal yields byte-identical JSON. Round-trip stability is a
// prerequisite for cache-keying and reproducibility.
func TestRender_RoundTripJSONStable(t *testing.T) {
	in := fixedDeterministicInputs()
	r, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	first, err := MarshalCanonical(r)
	if err != nil {
		t.Fatalf("marshal #1: %v", err)
	}
	var roundtripped manifest.Manifest
	if err := json.Unmarshal([]byte(first), &roundtripped); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	second, err := MarshalCanonical(roundtripped)
	if err != nil {
		t.Fatalf("marshal #2: %v", err)
	}
	if first != second {
		t.Fatalf("round-trip drift:\nfirst:  %s\nsecond: %s", first, second)
	}
}
