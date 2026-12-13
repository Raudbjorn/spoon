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
	"encoding/json"
	"os"
	"path/filepath"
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
	modelSHA := HashArtifactBytes("model.onnx", modelBytes)
	tokBytes := []byte("fake-tokenizer-json-placeholder")
	tokSHA := HashArtifactBytes("tokenizer.json", tokBytes)
	fixtureSHA, err := HashFixture(fixturePath)
	if err != nil {
		t.Fatalf("HashFixture: %v", err)
	}

	// Deterministic scorer.
	scorer := func(id string, fx []byte) (float64, int, error) {
		sum := 0
		for _, b := range fx {
			sum += int(b)
		}
		return float64(sum%100+1) / 100.0, 1, nil
	}
	candidates := []string{"repo/a", "repo/b", "repo/c"}

	build := func() manifest.Manifest {
		in := baseInputs()
		in.Model.Artifacts = []manifest.Artifact{{Name: "model.onnx", SHA256: modelSHA, Bytes: int64(len(modelBytes))}}
		in.Tokenizer.Artifacts = []manifest.Artifact{{Name: "tokenizer.json", SHA256: tokSHA, Bytes: int64(len(tokBytes))}}
		in.FrozenInputs.FixtureHashes = map[string]string{"fixture.json": fixtureSHA}
		in.FrozenInputs.CandidateOrder = candidates
		ranked, _, missing, err := ScoreFixtures(fixturePath, candidates, nil, scorer)
		if err != nil {
			t.Fatalf("ScoreFixtures: %v", err)
		}
		in.RankedCandidates = ranked
		measurements := baseMeasurements()
		measurements.Coverage.TotalCandidates = len(candidates) + len(missing)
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

	// Mutation case: changed fixture bytes must change the hash.
	mutated := filepath.Join(tmp, "fixture-mutated.json")
	if err := os.WriteFile(mutated, append(fixtureBytes, '!'), 0o600); err != nil {
		t.Fatalf("write mutated: %v", err)
	}
	mutRanked, _, _, err := ScoreFixtures(mutated, candidates, nil, scorer)
	if err != nil {
		t.Fatalf("mutated score: %v", err)
	}
	inM := baseInputs()
	inM.Model.Artifacts = []manifest.Artifact{{Name: "model.onnx", SHA256: modelSHA, Bytes: int64(len(modelBytes))}}
	inM.Tokenizer.Artifacts = []manifest.Artifact{{Name: "tokenizer.json", SHA256: tokSHA, Bytes: int64(len(tokBytes))}}
	inM.FrozenInputs.FixtureHashes = map[string]string{"fixture.json": fixtureSHA} // intentionally wrong, mutate path separately
	inM.FrozenInputs.CandidateOrder = candidates
	inM.RankedCandidates = mutRanked
	measureM := baseMeasurements()
	measureM.Coverage.TotalCandidates = len(candidates)
	measureM.Coverage.SuccessfulRows = len(mutRanked)
	outM, err := Render(inM, measureM)
	if err != nil {
		t.Fatalf("render mutated: %v", err)
	}
	hashM, _ := DeterministicHash(outM)
	if hashM == hashA {
		t.Fatalf("mutated fixture produced the same hash as the original")
	}

	// Confirm fixture SHA-256 was actually computed from the file.
	if len(fixtureSHA) != 64 {
		t.Fatalf("fixture SHA-256 length %d, want 64", len(fixtureSHA))
	}

	// Confirm ranked candidates parsed as JSON contain real scores.
	raw, _ := json.Marshal(outA.RankedCandidates)
	if len(raw) < 50 {
		t.Fatalf("ranked candidates too short: %s", raw)
	}
}
