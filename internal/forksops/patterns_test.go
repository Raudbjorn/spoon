package forksops

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/pattern"
	"github.com/svnbjrn/spoon/internal/repo"
)

func TestPatternsReuseEvidenceAndClock(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var calls int32
	now := time.Now().UTC()
	prov := countingFileForge{calls: &calls, fakeForge: &fakeForge{
		parent: forge.ParentData{DefaultBranch: "main", PushedAt: now.Add(-time.Hour)},
		forks:  []forge.T1Data{{ID: "fork/r", PushedAt: now}},
	}}
	cached := &forge.T2Data{Performed: true, AheadCount: 3, Commits: []forge.AheadCommit{
		{SHA: "a", Message: "new API", Timestamp: now.Add(-48 * time.Hour)},
		{SHA: "b", Message: "add rate limit", Timestamp: now.Add(-24 * time.Hour)},
		{SHA: "c", Message: "docs", Timestamp: now},
	}}
	for _, days := range []int{1, 45} {
		ch, err := Stream(t.Context(), prov, "o", "r", Options{
			Patterns: true, Tier: 2, Now: func() time.Time { return now.AddDate(0, 0, days) },
			CachedT2: func(forge.T1Data) *forge.T2Data { return cached },
		})
		if err != nil {
			t.Fatal(err)
		}
		r := <-ch
		if !r.T2FromCache || r.Pattern == nil || r.Pattern.Aliveness.CommitSignals == nil ||
			r.Pattern.Aliveness.QuietDays != days || (r.Pattern.Aliveness.Verdict == pattern.VerdictLiving) != (days >= 30) {
			t.Fatalf("cached pattern at %d days: %+v", days, r.Pattern)
		}
		for range ch {
			t.Error("unexpected extra fork")
		}
	}
	if calls != 0 {
		t.Fatalf("profiles caused %d commit-file requests", calls)
	}
}

type badPatternEmbedder struct{ stubEmbedder }

func (*badPatternEmbedder) Embed(_ context.Context, texts []string) ([]embed.Vector, error) {
	return make([]embed.Vector, len(texts)), nil
}

func TestPatternEmbeddingAndFallback(t *testing.T) {
	t2 := &forge.T2Data{Performed: true, Diffs: []forge.FileDiff{{Path: "cache/refresh.go"}}}
	for _, tc := range []struct {
		backend embed.Embedder
		method  string
	}{
		{&stubEmbedder{}, pattern.MethodEmbedding},
		{&badPatternEmbedder{}, pattern.MethodKeyword},
	} {
		rows := []Result{{T2: t2}, {T2: t2, T2FilesUnfetched: true}, {T2: &forge.T2Data{Performed: true}}}
		addPatternProfiles(t.Context(), rows, time.Now(), nil, ClusterOptions{Embedder: tc.backend, Categorize: true})
		p := rows[0].Pattern
		if p.ForcePairMethod != tc.method || rows[1].Pattern.ForcePairMethod != "" || rows[2].Pattern.ForcePairMethod != "" {
			t.Fatalf("incorrect method or empty digest classified: %+v", rows)
		}
		if tc.method == pattern.MethodKeyword && (len(p.ForcePairs) == 0 || !strings.Contains(strings.Join(p.Unavailable, " "), "embedding failed")) {
			t.Fatalf("missing fallback: %+v", p)
		}
	}
}

type patternForge struct {
	fakeForge
	host     string
	provider forge.Provider
}

func (p patternForge) Auth(context.Context) (forge.AuthInfo, error) {
	return forge.AuthInfo{Provider: p.provider, Host: p.host}, nil
}

func TestPatternCentralityChecksBaseline(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	err := repo.SaveCache(repo.DirectoryCentrality{Provider: "github", Host: "github.com", Owner: "o", Repo: "r", ComputedAt: time.Now(), DirScore: map[string]float64{"src/": .9}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		host, root string
		want       bool
	}{
		{"github.com", "", true}, {"", "", false}, {"example.com", "", false}, {"github.com", "root/r", false},
	} {
		c := patternCentrality(t.Context(), &patternForge{host: tc.host}, forge.ParentData{SourceFullPath: tc.root}, "o", "r", ClusterOptions{})
		if (c != nil) != tc.want {
			t.Errorf("wrong centrality for %s %s: %v", tc.host, tc.root, c)
		}
	}
}

func TestPatternCentralityRejectsLegacyCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	err := repo.SaveCache(repo.DirectoryCentrality{Provider: "github", Owner: "o", Repo: "r", ComputedAt: time.Now(), DirScore: map[string]float64{"src/": .9}})
	if err != nil {
		t.Fatal(err)
	}
	if got := patternCentrality(t.Context(), &patternForge{host: "github.com"}, forge.ParentData{}, "o", "r", ClusterOptions{}); got != nil {
		t.Fatal("reused centrality without a known source host")
	}
}

func TestPatternsLegacyCappedGiteaComparison(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Now().UTC()
	// Pin the same upstream so this exercises capped history on an eligible cache hit.
	cache := &forge.T2Data{Performed: true, UpstreamHeadSHA: "tip", FilesTruncated: true, AheadCount: 3, Commits: []forge.AheadCommit{
		{SHA: "a", Message: "one", Timestamp: now.AddDate(0, 0, -45)},
		{SHA: "b", Message: "two", Timestamp: now.AddDate(0, 0, -44)},
		{SHA: "c", Message: "three", Timestamp: now.AddDate(0, 0, -43)},
	}}
	for _, provider := range []forge.Provider{forge.ProviderGitea, forge.ProviderGitHub} {
		prov := &patternForge{provider: provider, fakeForge: fakeForge{parent: forge.ParentData{DefaultBranch: "main", HeadSHA: "tip"}, forks: []forge.T1Data{{ID: "fork/r", PushedAt: now}}}}
		ch, err := Stream(t.Context(), prov, "o", "r", Options{Patterns: true, Tier: 2, CachedT2: func(forge.T1Data) *forge.T2Data { return cache }})
		if err != nil {
			t.Fatal(err)
		}
		r := <-ch
		if !r.T2FromCache || r.Pattern == nil || (r.Pattern.Aliveness.CommitSignals == nil) != (provider == forge.ProviderGitea) {
			t.Fatalf("wrong legacy history for %s: %+v", provider, r.Pattern)
		}
		for range ch {
			t.Error("unexpected extra fork")
		}
	}
	if cache.CommitsTruncated {
		t.Fatal("mutated shared cache")
	}
}
