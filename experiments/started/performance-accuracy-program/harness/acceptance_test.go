// acceptance_test.go is the binding W0.1 acceptance gate. It exercises
// the real collection seam (HashFixture / HashArtifactBytes /
// ScoreFixtures) twice with byte-identical inputs and asserts:
//
//   - identical fixture SHA-256s (read from real temp files);
//   - identical model/tokenizer artifact SHA-256s;
//   - identical deterministic manifest hash;
//   - byte-equal ranked candidates;
//   - byte-equal canonical JSON;
//   - timing fields may vary without changing the deterministic hash;
//   - mutating the fixture bytes changes the hash.
package harness

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/svnbjrn/spoon/experiments/started/performance-accuracy-program/manifest"
)

func TestAcceptance_TwoRunsProduceIdenticalDeterministicOutput(t *testing.T) {
	tmp := t.TempDir()
	fixturePath := filepath.Join(tmp, "fixture.json")
	fixtureBytes := []byte(`{"candidates":3,"weights":[1.0,0.5,0.1]}`)
	if err := os.WriteFile(fixturePath, fixtureBytes, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	modelBytes := []byte("fake-onnx-weights-placeholder")
	tokBytes := []byte("fake-tokenizer-json-placeholder")
	// A fixed score isolates fixture provenance from ranking changes.
	scorer := func(string, []byte) (float64, int, error) { return 0.5, 1, nil }
	candidates := []string{"repo/a", "repo/b", "repo/c"}

	build := func() manifest.Manifest {
		fixtureSHA, err := HashFixture(fixturePath)
		if err != nil {
			t.Fatal(err)
		}
		in := baseInputs()
		in.Model.Artifacts = []manifest.Artifact{{Name: "model.onnx", SHA256: HashArtifactBytes(modelBytes), Bytes: int64(len(modelBytes))}}
		in.Tokenizer.Artifacts = []manifest.Artifact{{Name: "tokenizer.json", SHA256: HashArtifactBytes(tokBytes), Bytes: int64(len(tokBytes))}}
		in.FrozenInputs.FixtureHashes = map[string]string{"fixture.json": fixtureSHA}
		in.FrozenInputs.CandidateOrder = candidates
		ranked, _, missing, err := ScoreFixtures(fixturePath, candidates, nil, scorer)
		if err != nil {
			t.Fatalf("ScoreFixtures: %v", err)
		}
		in.RankedCandidates = ranked
		measurements := baseMeasurements()
		measurements.Coverage.TotalCandidates = len(candidates)
		measurements.Coverage.SuccessfulRows = len(ranked)
		measurements.Coverage.MissingRows = missing
		out, err := Render(in, measurements)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return out
	}

	outA := build()
	outB := build()

	hashA, err := DeterministicHash(outA)
	if err != nil {
		t.Fatalf("hash A: %v", err)
	}
	hashB, err := DeterministicHash(outB)
	if err != nil {
		t.Fatalf("hash B: %v", err)
	}
	if hashA != hashB {
		t.Fatalf("deterministic hash drift:\n  A: %s\n  B: %s", hashA, hashB)
	}
	canonA, err := MarshalCanonical(outA)
	if err != nil {
		t.Fatalf("marshal A: %v", err)
	}
	canonB, err := MarshalCanonical(outB)
	if err != nil {
		t.Fatalf("marshal B: %v", err)
	}
	if canonA != canonB {
		t.Fatalf("canonical JSON drift (%d vs %d bytes)", len(canonA), len(canonB))
	}

	outB.Measurements.WallTimeMS++
	if hash, err := DeterministicHash(outB); err != nil || hash != hashA {
		t.Fatalf("timing changed identity: %s, %v", hash, err)
	}
	if err := os.WriteFile(fixturePath, append(fixtureBytes, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	mutated := build()
	if !reflect.DeepEqual(outA.RankedCandidates, mutated.RankedCandidates) {
		t.Fatal("mutation must preserve scores")
	}
	hashM, err := DeterministicHash(mutated)
	if err != nil {
		t.Fatal(err)
	}
	if hashM == hashA || outA.FrozenInputs.FixtureHashes["fixture.json"] == mutated.FrozenInputs.FixtureHashes["fixture.json"] {
		t.Fatal("fixture mutation did not change identity")
	}
}

func TestArtifactChecksum(t *testing.T) {
	if got := HashArtifactBytes([]byte("abc")); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("SHA-256(abc) = %s", got)
	}
}
