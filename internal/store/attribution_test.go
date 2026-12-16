package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

type countingCompare struct {
	forge.Forge
	calls int
}

func (c *countingCompare) Compare(context.Context, forge.T1Data, string) (forge.T2Data, error) {
	c.calls++
	const patch = "@@ -2 +2 @@ func Load() {\n-old\n+new"
	return forge.T2Data{
		Performed: true, ComparedBranch: "main", BaseSHA: "base", HeadSHA: "tip",
		Diffs: []forge.FileDiff{
			{Path: "a.go", PreviousPath: "old.go", Status: "renamed", Patch: patch, Additions: 1, Deletions: 1},
			{Path: "b.go", Patch: patch, Additions: 1, Deletions: 1},
			{Path: "c.go"},
			{Path: "d.go", Patch: "@@ -1 +1 @@ free text\n-old\n+new", Additions: 1, Deletions: 1},
			{Path: "e.go", Patch: "@@ -1 +1 @@ func x()\n-old"},
			{Path: "f.go", Patch: patch, Additions: 2, Deletions: 1},
			{Path: "g.go", Patch: "@@ -1 +1 @@ func Load()\n stay"},
			{Path: "h.go", Patch: strings.Repeat("x", maxAnchorPatchBytes+1)},
		},
	}, nil
}

func TestComparisonUnits(t *testing.T) {
	t.Setenv("TURSO_DATABASE_URL", "")
	t.Setenv("TURSO_AUTH_TOKEN", "")
	db, err := Open(filepath.Join(t.TempDir(), "test-attribution.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	now := time.Now().UTC()
	repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", AuthScopeID: "scope"}
	t1 := forge.T1Data{ID: "fork", DefaultBranch: "main", PushedAt: now}
	provider := &countingCompare{}
	t2, err := provider.Compare(ctx, t1, "main")
	if err != nil {
		t.Fatal(err)
	}
	save := func(data *forge.T2Data) {
		t.Helper()
		if err := db.UpsertSnapshot(ctx, SnapshotFromForge(repo, t1, data, 1, 2, now)); err != nil {
			t.Fatal(err)
		}
	}
	save(&t2)
	save(&t2)
	save(nil)
	key := SnapshotFromForge(repo, t1, nil, 0, 0, now).ForkKey()
	read := func(base, head string, want int) []TouchedUnitRecord {
		t.Helper()
		rows, err := db.GetComparisonUnits(ctx, key, base, head)
		if err != nil || len(rows) != want {
			t.Fatalf("read %s..%s = %+v, %v, want %d records", base, head, rows, err, want)
		}
		return rows
	}
	snap, err := db.LoadRepoSnapshot(ctx, repo.Provider, repo.Host, repo.Owner, repo.Name)
	if err != nil {
		t.Fatal(err)
	}
	cached := snap.ValidT2(t1)
	if cached == nil || len(cached.Diffs) != len(t2.Diffs) || cached.Diffs[0].Patch != "" {
		t.Fatalf("expected a patch-free cached comparison, got %+v", cached)
	}
	rows := read(cached.BaseSHA, cached.HeadSHA, len(t2.Diffs))
	if rows[0].Path != "a.go" || rows[0].PreviousPath != "old.go" || rows[1].Path != "b.go" {
		t.Fatalf("rename or path lost: %+v", rows)
	}
	for _, r := range rows[:2] {
		var units []struct{ Name, Kind string }
		if err := json.Unmarshal([]byte(r.UnitsJSON), &units); err != nil || len(units) != 1 ||
			units[0].Name != "Load" || units[0].Kind != "hunk-context" || r.Tier != 0 || r.SkippedReason != "" {
			t.Fatalf("bad attribution %+v, err %v", r, err)
		}
	}
	for i, want := range []string{"missing patch", "context", "incomplete", "counts", "no changed", "byte limit"} {
		if r := rows[i+2]; !strings.Contains(r.SkippedReason, want) || r.UnitsJSON != "[]" {
			t.Fatalf("missing skip evidence %q in %+v", want, r)
		}
	}
	t2.Diffs = t2.Diffs[:1]
	save(&t2)
	read("base", "tip", 1)
	t2.BaseSHA = "new-base"
	save(&t2)
	read("base", "tip", 0)
	read("new-base", "tip", 1)
	t2.HeadSHA = "new-tip"
	save(&t2)
	read("new-base", "tip", 0)
	read("new-base", "new-tip", 1)
	// Failing to persist a new attribution must also roll back the T2 replacement.
	if _, err := db.db.Exec("CREATE TRIGGER stop_anchor BEFORE INSERT ON touched_units BEGIN SELECT RAISE(ABORT, 'stop'); END"); err != nil {
		t.Fatal(err)
	}
	t2.HeadSHA = "failed-tip"
	if err := db.UpsertSnapshot(ctx, SnapshotFromForge(repo, t1, &t2, 1, 2, now)); err == nil {
		t.Fatal("expected attribution write failure")
	}
	read("new-base", "new-tip", 1)
	read("new-base", "failed-tip", 0)
	t1.PushedAt = now.Add(time.Minute)
	save(nil)
	read("new-base", "new-tip", 0)
	repo.AuthScopeID = "new-scope"
	save(nil)
	if raw, err := db.GetTouchedUnits(ctx, key); err != nil || len(raw) != 0 {
		t.Fatalf("scope change left attribution %+v, %v", raw, err)
	}
	if provider.calls != 1 {
		t.Fatalf("saw %d compares for one acquisition", provider.calls)
	}
}
