package pattern

import (
	"context"
	"testing"

	"github.com/svnbjrn/spoon/internal/embed"
)

func TestKeywordForcePairsMatchesThroughputStability(t *testing.T) {
	digest := "add rate limit to api client\nimplement retry with backoff\ninternal/limiter/limiter.go"
	pairs := KeywordForcePairs(digest)
	if len(pairs) == 0 {
		t.Fatal("expected at least one force-pair match")
	}
	if pairs[0].Name != "throughput-vs-stability" {
		t.Errorf("top pair = %q, want throughput-vs-stability (all: %+v)", pairs[0].Name, pairs)
	}
}

func TestKeywordForcePairsFloorsSingleHit(t *testing.T) {
	// One keyword hit ("cache") must not clear the floor — a single word is
	// not evidence of a tension.
	pairs := KeywordForcePairs("add cache directory to gitignore")
	for _, p := range pairs {
		if p.Name == "freshness-vs-correctness" {
			t.Errorf("single keyword hit must not match, got %+v", pairs)
		}
	}
}

func TestKeywordForcePairsEmptyDigest(t *testing.T) {
	if pairs := KeywordForcePairs("  \n "); pairs != nil {
		t.Errorf("empty digest must return nil, got %+v", pairs)
	}
}

// stubEmbedder returns crafted unit vectors: every anchor gets a distinct
// basis vector; digests copy the vector of the anchor they should match.
type stubEmbedder struct{ match []int } // match[i] = anchor index for digest i

func (s stubEmbedder) Dim() int { return len(DefaultForcePairs) }
func (s stubEmbedder) Embed(_ context.Context, texts []string) ([]embed.Vector, error) {
	n := len(DefaultForcePairs)
	out := make([]embed.Vector, len(texts))
	for i := range texts {
		v := make(embed.Vector, n)
		if i < n {
			v[i] = 1 // anchor i
		} else {
			v[s.match[i-n]] = 1 // digest copies its target anchor
		}
		out[i] = v
	}
	return out, nil
}

func TestEmbedForcePairsRanksByCosine(t *testing.T) {
	digests := []string{"d0", "d1"}
	e := stubEmbedder{match: []int{3, 0}}
	got, err := EmbedForcePairs(context.Background(), e, digests)
	if err != nil {
		t.Fatalf("EmbedForcePairs: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d results, want 2", len(got))
	}
	if len(got[0]) == 0 || got[0][0].Name != DefaultForcePairs[3].Name {
		t.Errorf("digest 0 top = %+v, want %s", got[0], DefaultForcePairs[3].Name)
	}
	if len(got[1]) == 0 || got[1][0].Name != DefaultForcePairs[0].Name {
		t.Errorf("digest 1 top = %+v, want %s", got[1], DefaultForcePairs[0].Name)
	}
	if got[0][0].Score < forcePairMinMargin {
		t.Errorf("matched margin %f below floor", got[0][0].Score)
	}
}

// flatEmbedder returns the same vector for every text: every anchor is
// equally similar to every digest, so no pair discriminates.
type flatEmbedder struct{}

func (flatEmbedder) Dim() int { return 4 }
func (flatEmbedder) Embed(_ context.Context, texts []string) ([]embed.Vector, error) {
	out := make([]embed.Vector, len(texts))
	for i := range texts {
		out[i] = embed.Vector{1, 0, 0, 0}
	}
	return out, nil
}

func TestEmbedForcePairsRejectsUniformSimilarity(t *testing.T) {
	// Dense encoders compress cosine ranges; a digest that sits equally close
	// to every anchor (here: identically close) carries no signal and must
	// match nothing, even though every absolute similarity is high.
	got, err := EmbedForcePairs(context.Background(), flatEmbedder{}, []string{"d0"})
	if err != nil {
		t.Fatalf("EmbedForcePairs: %v", err)
	}
	if len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("uniform similarity must yield no matches, got %+v", got)
	}
}

func TestForcePairAnchorsNameTwoOpposingPulls(t *testing.T) {
	// Guard the library's discipline: every pair name must be of the form
	// "<force>-vs-<force>" — a pair, not a category.
	for _, fp := range DefaultForcePairs {
		if !containsVs(fp.Name) {
			t.Errorf("force pair %q does not name two opposing pulls", fp.Name)
		}
		if len(fp.Keywords) < 5 {
			t.Errorf("force pair %q has %d keywords; the keyword fallback needs >= 5", fp.Name, len(fp.Keywords))
		}
	}
}

func containsVs(name string) bool {
	for i := 0; i+4 <= len(name); i++ {
		if name[i:i+4] == "-vs-" {
			return true
		}
	}
	return false
}
