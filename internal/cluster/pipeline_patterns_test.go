package cluster

import (
	"bytes"
	"context"
	"testing"

	"github.com/svnbjrn/spoon/internal/pattern"
)

func patternsTestInputs() PipelineInputs {
	return PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks: []EnrichedFork{
			makePipelineFork("o/a1", 3, []string{"Alpha/x.go", "Alpha/y.go"}, 90),
			makePipelineFork("o/a2", 4, []string{"Alpha/z.go", "Alpha/w.go"}, 85),
			makePipelineFork("o/a3", 5, []string{"Alpha/m.go", "Alpha/n.go"}, 80),
		},
	}
}

func TestPipeline_PatternsKeywordPathAndWriteBack(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	opts := PipelineOptions{
		Enabled:        true,
		TopN:           10,
		Epsilon:        0.6,
		MinClusterSize: 3,
		Embedder:       pipelineStubEmbedder{},
		// EmbedderID empty → builtin/lexical semantics → keyword force-pairs.
		Patterns: true,
	}
	inputs := patternsTestInputs()

	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil || skip != nil {
		t.Fatalf("RunPipeline: err=%v skip=%+v\nlog: %s", err, skip, buf.String())
	}
	for _, ef := range inputs.Forks {
		p := ef.Heat.Pattern
		if p == nil {
			t.Fatalf("fork %s: Pattern not written back", ef.T1.ID)
		}
		if p.ForcePairMethod != pattern.MethodKeyword {
			t.Errorf("fork %s: ForcePairMethod = %q, want %q", ef.T1.ID, p.ForcePairMethod, pattern.MethodKeyword)
		}
		if len(p.Seams) == 0 || p.Seams[0].Dir != "Alpha/" {
			t.Errorf("fork %s: seams = %+v, want top seam Alpha/", ef.T1.ID, p.Seams)
		}
		if p.SeamConcentration != 1.0 {
			t.Errorf("fork %s: SeamConcentration = %f, want 1.0", ef.T1.ID, p.SeamConcentration)
		}
		// Fixture commits carry no timestamps: the verdict must be honest
		// about it, not fabricated.
		if p.Aliveness.Verdict != pattern.VerdictInsufficient {
			t.Errorf("fork %s: verdict = %q, want %q (no timestamps in fixture)",
				ef.T1.ID, p.Aliveness.Verdict, pattern.VerdictInsufficient)
		}
	}
}

func TestPipeline_PatternsEmbeddingPathAndCacheRoundTrip(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	opts := PipelineOptions{
		Enabled:        true,
		TopN:           10,
		Epsilon:        0.6,
		MinClusterSize: 3,
		Embedder:       pipelineStubEmbedder{},
		EmbedderID:     "stub-semantic-v1", // non-empty → embedding force-pairs
		Patterns:       true,
	}
	inputs := patternsTestInputs()

	var buf bytes.Buffer
	if skip, err := RunPipeline(context.Background(), opts, inputs, &buf); err != nil || skip != nil {
		t.Fatalf("RunPipeline: err=%v skip=%+v\nlog: %s", err, skip, buf.String())
	}
	for _, ef := range inputs.Forks {
		p := ef.Heat.Pattern
		if p == nil {
			t.Fatalf("fork %s: Pattern not written back", ef.T1.ID)
		}
		if p.ForcePairMethod != pattern.MethodEmbedding {
			t.Errorf("fork %s: ForcePairMethod = %q, want %q", ef.T1.ID, p.ForcePairMethod, pattern.MethodEmbedding)
		}
	}

	// Second run with fresh HeatResults must restore profiles from the cache.
	second := patternsTestInputs()
	buf.Reset()
	if skip, err := RunPipeline(context.Background(), opts, second, &buf); err != nil || skip != nil {
		t.Fatalf("RunPipeline (cache): err=%v skip=%+v\nlog: %s", err, skip, buf.String())
	}
	if !bytes.Contains(buf.Bytes(), []byte("cache hit")) {
		t.Fatalf("expected cache hit on second run\nlog: %s", buf.String())
	}
	for _, ef := range second.Forks {
		if ef.Heat.Pattern == nil {
			t.Errorf("fork %s: Pattern not restored from cluster cache", ef.T1.ID)
		}
	}
}
