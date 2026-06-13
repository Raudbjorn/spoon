package cluster

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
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

// fakeCommitFiles returns the same file for every commit and counts calls.
type fakeCommitFiles struct {
	calls int
	path  string
}

func (f *fakeCommitFiles) CommitFiles(_ context.Context, _, _, _ string) ([]forge.FileDiff, error) {
	f.calls++
	return []forge.FileDiff{{Path: f.path, Additions: 3, Deletions: 1}}, nil
}

// fakeReadmes serves a baseline README for the upstream and an extended one
// for every fork.
type fakeReadmes struct{}

func (fakeReadmes) FetchReadme(_ context.Context, owner, _ string) (string, error) {
	const base = "# tool\n\nA fast tool.\n"
	if owner == "up" {
		return base, nil
	}
	return base + "\nThis fork adds rate limit and retry with backoff so the queue stops timing out under load.\n", nil
}

func TestPipeline_PatternsBackfillAndRichDigest(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	// A fork whose record only becomes legible with per-commit files: three
	// fix commits re-touching the same path, separated by a feature commit.
	churn := makePipelineFork("o/churny", 4, []string{"Alpha/x.go"}, 88)
	base := time.Now().Add(-60 * 24 * time.Hour)
	churn.T2.Commits = []forge.AheadCommit{
		{SHA: "c1", Message: "fix token refresh", Timestamp: base},
		{SHA: "c2", Message: "add streaming", Timestamp: base.Add(10 * 24 * time.Hour)},
		{SHA: "c3", Message: "fix token refresh race", Timestamp: base.Add(20 * 24 * time.Hour)},
		{SHA: "c4", Message: "fix token refresh again", Timestamp: base.Add(50 * 24 * time.Hour)},
	}

	// A fork with more ahead commits than the backfill cap.
	big := makePipelineFork("o/big", 30, []string{"Alpha/y.go"}, 70)
	big.T2.Commits = nil
	for i := 0; i < patternCommitFilesPerFork+5; i++ {
		big.T2.Commits = append(big.T2.Commits, forge.AheadCommit{
			SHA:       fmt.Sprintf("b%02d", i),
			Message:   fmt.Sprintf("change %02d", i),
			Timestamp: base.Add(time.Duration(i) * 24 * time.Hour),
		})
	}

	src := &fakeCommitFiles{path: "internal/auth/token.go"}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         []EnrichedFork{churn, big, makePipelineFork("o/a3", 5, []string{"Alpha/m.go"}, 60)},
		ReadmeFetcher: fakeReadmes{},
		CommitFiles:   src,
	}
	opts := PipelineOptions{
		Enabled:        true,
		TopN:           10,
		Epsilon:        0.6,
		MinClusterSize: 3,
		Embedder:       pipelineStubEmbedder{},
		Patterns:       true,
	}

	var buf bytes.Buffer
	if skip, err := RunPipeline(context.Background(), opts, inputs, &buf); err != nil || skip != nil {
		t.Fatalf("RunPipeline: err=%v skip=%+v\nlog: %s", err, skip, buf.String())
	}

	// Backfill made path-level re-eruption fire on the churny fork.
	cp := inputs.Forks[0].Heat.Pattern
	if cp == nil {
		t.Fatal("churny fork: no pattern profile")
	}
	if cp.Aliveness.Verdict != pattern.VerdictDead || cp.Aliveness.ReeruptionCount < 1 {
		t.Errorf("churny fork: verdict=%q reeruption=%d, want dead with >=1 (signals: %v)",
			cp.Aliveness.Verdict, cp.Aliveness.ReeruptionCount, cp.Aliveness.Signals)
	}
	foundPath := false
	for _, m := range cp.Misfits {
		if m.Kind == "re-eruption" && strings.Contains(m.Evidence, "internal/auth/token.go") {
			foundPath = true
		}
	}
	if !foundPath {
		t.Errorf("churny fork: want path-level re-eruption misfit, got %+v", cp.Misfits)
	}

	// The README delta reached the digest: the keyword method sees the
	// fork-only prose and matches throughput-vs-stability.
	gotPair := false
	for _, fp := range cp.ForcePairs {
		if fp.Name == "throughput-vs-stability" {
			gotPair = true
		}
	}
	if !gotPair {
		t.Errorf("churny fork: README delta should drive throughput-vs-stability, got %+v", cp.ForcePairs)
	}

	// The big fork is capped and the truncation is recorded.
	bp := inputs.Forks[1].Heat.Pattern
	if bp == nil {
		t.Fatal("big fork: no pattern profile")
	}
	noted := false
	for _, u := range bp.Unavailable {
		if strings.Contains(u, fmt.Sprintf("most recent %d of %d", patternCommitFilesPerFork, patternCommitFilesPerFork+5)) {
			noted = true
		}
	}
	if !noted {
		t.Errorf("big fork: missing coverage note, got %v", bp.Unavailable)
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
