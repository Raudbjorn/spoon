// acceptance_test.go is the W0.1 acceptance test. It runs the harness
// twice with byte-identical deterministic inputs and asserts:
//
//   - identical fixture/model SHA-256 hashes;
//   - identical deterministic manifest hashes;
//   - byte-equal ranking outputs;
//   - nondeterministic measurements may differ between runs without
//     changing the deterministic hash.
//
// This is the file the W0.1 brief points at when it requires "two
// repeated equivalent runs have identical deterministic fixture/model
// hashes and ranking outputs".
package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// TestAcceptance_TwoRunsProduceIdenticalDeterministicOutput is the
// binding acceptance gate. Run it with -count=1 to bypass test caching.
func TestAcceptance_TwoRunsProduceIdenticalDeterministicOutput(t *testing.T) {
	inA := fixedDeterministicInputs()
	mA := fixedMeasurements()
	inB := fixedDeterministicInputs() // byte-equal fixture
	mB := fixedMeasurements()         // byte-equal measurements

	outA, err := Render(inA, mA)
	if err != nil {
		t.Fatalf("render A: %v", err)
	}
	outB, err := Render(inB, mB)
	if err != nil {
		t.Fatalf("render B: %v", err)
	}

	hashA := DeterministicHash(outA)
	hashB := DeterministicHash(outB)
	if hashA != hashB {
		t.Fatalf("deterministic manifest hash drifted:\n  run A: %s\n  run B: %s", hashA, hashB)
	}

	// Fixture hashes must match across the two runs.
	for k, v := range inA.FrozenInputs.FixtureHashes {
		if got := inB.FrozenInputs.FixtureHashes[k]; got != v {
			t.Fatalf("fixture hash for %q drifted: %q vs %q", k, v, got)
		}
	}
	// Model artifact SHA-256 values must match.
	for i, a := range inA.Model.Artifacts {
		if b := inB.Model.Artifacts[i]; a.SHA256 != b.SHA256 {
			t.Fatalf("artifact %d SHA-256 drifted: %q vs %q", i, a.SHA256, b.SHA256)
		}
	}

	// Ranking output must be byte-equal (slice equality via the manifest
	// type compares Score float64 bit-for-bit when the inputs are equal).
	if len(outA.RankedCandidates) != len(outB.RankedCandidates) {
		t.Fatalf("ranked-candidate length drift: %d vs %d", len(outA.RankedCandidates), len(outB.RankedCandidates))
	}
	for i := range outA.RankedCandidates {
		a := outA.RankedCandidates[i]
		b := outB.RankedCandidates[i]
		if a.ID != b.ID || a.Score != b.Score || a.Tier != b.Tier {
			t.Fatalf("ranked candidate %d drifted: %+v vs %+v", i, a, b)
		}
	}

	// Cross-check: the canonical JSON of both runs must hash equal.
	canonA, err := MarshalCanonical(outA)
	if err != nil {
		t.Fatalf("marshal A: %v", err)
	}
	canonB, err := MarshalCanonical(outB)
	if err != nil {
		t.Fatalf("marshal B: %v", err)
	}
	if sha256OfHex(t, canonA) != sha256OfHex(t, canonB) {
		t.Fatalf("canonical JSON SHA drifted:\n  A: %s\n  B: %s", canonA, canonB)
	}
}

// TestAcceptance_NondeterministicTimingsDoNotPerturbDeterministicHash
// confirms that varying measurements across runs does NOT change the
// deterministic hash — the binding rule for separating
// "deterministic" from "nondeterministic" inputs.
func TestAcceptance_NondeterministicTimingsDoNotPerturbDeterministicHash(t *testing.T) {
	in := fixedDeterministicInputs()
	mFast := fixedMeasurements()
	mSlow := fixedMeasurements()
	mSlow.WallTimeMS = 999_999
	mSlow.P50MS = 33
	mSlow.P95MS = 99
	mSlow.PeakRSSMiB = 4096
	mSlow.PeakVRAMMiB = 2048

	rFast, err := Render(in, mFast)
	if err != nil {
		t.Fatalf("render fast: %v", err)
	}
	rSlow, err := Render(in, mSlow)
	if err != nil {
		t.Fatalf("render slow: %v", err)
	}
	if DeterministicHash(rFast) != DeterministicHash(rSlow) {
		t.Fatalf("timing fields leaked into DeterministicHash")
	}
}

// TestAcceptance_NilVsEmptyProvenance is the structural rule that the
// JSON round-trip preserves the distinction between "absent" (nil)
// and "explicit empty" ([]).
func TestAcceptance_NilVsEmptyProvenance(t *testing.T) {
	in := fixedDeterministicInputs()
	in.DirtyPaths = nil
	if _, err := Render(in, fixedMeasurements()); err == nil {
		t.Fatal("nil dirtyPaths must be rejected")
	}
	in.DirtyPaths = []string{}
	r, err := Render(in, fixedMeasurements())
	if err != nil {
		t.Fatalf("explicit empty must pass: %v", err)
	}
	if r.Provenance.DirtyPaths == nil {
		t.Fatal("explicit empty must remain non-nil after render")
	}
	if len(r.Provenance.DirtyPaths) != 0 {
		t.Fatalf("explicit empty must remain zero-length, got %d", len(r.Provenance.DirtyPaths))
	}
}

// sha256OfHex hashes a string and returns lowercase hex.
func sha256OfHex(t *testing.T, s string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
