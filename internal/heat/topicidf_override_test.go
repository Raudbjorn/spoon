package heat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTopicIDFOverrideValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corpus.json")
	if corpus, err := LoadTopicIDFOverride("", ""); err != nil || corpus != nil {
		t.Fatalf("unexpected default: %v %v", corpus, err)
	}
	if _, err := LoadTopicIDFOverride("", dir); err == nil || !strings.Contains(err.Error(), "SPOON_TOPIC_IDF") {
		t.Fatalf("accepted directory: %v", err)
	}
	for i, data := range []string{"", "null", "[]", "{}", `{"x":null}`, `{"x":"4"}`, `{"x":-1}`, `{"x":1e999}`, `{"a":4,"a":5}`, `{"":1}`, `{" topic":1}`, `{"x":2} []`, `{"x":4`, "{\"\xff\":1}", strings.Repeat(" ", maxTopicIDFBytes) + `{"a":2}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if corpus, err := LoadTopicIDFOverride(path, ""); err == nil || corpus != nil || !strings.Contains(err.Error(), "--topic-idf") {
			t.Fatalf("case %d accepted or misattributed: %v", i, err)
		}
	}
	if err := os.WriteFile(path, []byte(`{"rare":9,"common":0,"ordinary":2.25}`), 0600); err != nil {
		t.Fatal(err)
	}
	corpus, err := LoadTopicIDFOverride(path, path+".missing")
	if err != nil || corpus.forTopic("common") != 1 || corpus.forTopic("rare") != 8 || corpus.forTopic("ordinary") != 2.25 || corpus.forTopic("kubernetes") != 1 {
		t.Fatalf("expected a replacement with bounded scores, got %v %v", corpus, err)
	}
}

func TestTopicIDFScorerIsolation(t *testing.T) {
	corpus := TopicIDF{"fork-fixture": 4}
	base := NewScorer(nil)
	custom := base.WithTopicIDF(corpus)
	corpus["fork-fixture"] = 1
	for _, tc := range []struct {
		name   string
		scorer *Scorer
		want   float64
	}{{"custom", custom, 15}, {"default", base, 20}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result := HeatResult{Score: 20}
			tc.scorer.Finalize(&result, 0, PenaltyInput{AheadKnown: true, AheadAllBranches: 1, ParentTopics: []string{"parent-fixture"}, ForkTopics: []string{"fork-fixture"}})
			if result.Score != tc.want {
				t.Fatalf("got %v, want %v", result.Score, tc.want)
			}
		})
	}
}

func TestTopicIDFMalformedJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "malformed.json")
	for _, bad := range []string{`{"x":}`, `{"x":`, `{"x":1`, `{not-a-key:2}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadTopicIDFOverride(path, ""); err == nil || !strings.Contains(err.Error(), "invalid JSON") || !strings.Contains(err.Error(), "byte") {
			t.Errorf("expected an actionable JSON parse error for %q, got %v", bad, err)
		}
	}
}
