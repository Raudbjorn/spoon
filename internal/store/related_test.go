package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestRelatedSnapshotEvidenceLifecycle(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: now, LastSeen: now}
	t1 := forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", DefaultBranch: "main", PushedAt: now,
		Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/repo", CandidateRepo: "other/copy", UpstreamHeadSHA: "up1", CandidateHeadSHA: "copy1", CommonAncestorSHA: "base", VerifiedAt: now}}
	t2 := &forge.T2Data{Performed: true, BaselineRepo: "up/repo", BaselineBranch: "main", UpstreamHeadSHA: "up1", HeadSHA: "copy1", BaseSHA: "base", ComparedBranch: "main", AheadCount: 1,
		Commits: []forge.AheadCommit{{SHA: "copy1", Message: "feature", Timestamp: now}}, Diffs: []forge.FileDiff{{Path: "file.go", Patch: "patch"}}}
	save := func(t2 *forge.T2Data, document bool) {
		t.Helper()
		snap := SnapshotFromForge(repo, t1, t2, 1, 2, now)
		if document {
			snap.Document = DocumentRecord{DocumentID: DocumentID(snap.ForkKey()), ContentHash: "hash", Body: "old feature", UpdatedAt: now}
		}
		if err := s.UpsertSnapshot(ctx, snap); err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s count=%d want=%d", table, got, want)
		}
	}
	save(t2, true)
	forkKey := ForkKey(RepoKey("github", "github.com", "up", "repo"), t1.ID)
	if err := s.UpsertEmbeddings(ctx, []EmbeddingRecord{{DocumentID: DocumentID(forkKey), Model: "fixture", Dim: 1, Vector: []byte{0, 0, 0, 0}, ContentHash: "hash", CreatedAt: now}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO touched_units(fork_key,path,base_sha,head_sha,tier,units_json) VALUES(?,?,?,?,?,?)`, forkKey, "file.go", "base", "copy1", 1, "[]"); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.LoadRepoSnapshot(ctx, "github", "github.com", "up", "repo")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ValidT2(t1) != nil {
		t.Fatal("related comparison reused without fresh verification")
	}
	if loaded.Forks[0].T1.Relationship.CommonAncestorSHA != "base" || loaded.Forks[0].T2.UpstreamHeadSHA != "up1" {
		t.Fatal("lost provenance")
	}
	// Time alone and a degraded acquisition must preserve historical enrichment.
	t1.Relationship.VerifiedAt = now.Add(time.Hour)
	save(nil, false)
	count("documents", 1)
	count("commits", 1)
	save(&forge.T2Data{UnavailableReason: "timeout"}, false)
	count("documents", 1)
	count("commits", 1)
	// A proven upstream-only move invalidates evidence even if pushed_at is unchanged.
	t1.Relationship.UpstreamHeadSHA = "up2"
	save(nil, false)
	count("documents", 0)
	count("commits", 0)
	count("compare_files", 0)
	count("embeddings", 0)
	count("touched_units", 0)
	if err := s.InvalidateRelated(ctx, "github", "github.com", "up", "repo", "OTHER/COPY", now.Add(2*time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	count("forks", 0)
	// An authoritative candidate outcome cannot delete a native row with that name.
	t1.Relationship = nil
	save(nil, false)
	if err := s.InvalidateRelated(ctx, "github", "github.com", "up", "repo", "other/copy", now.Add(2*time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	count("forks", 1)
}

func TestRelatedComparisonBaselineInvalidatesDerivedEvidence(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: now, LastSeen: now}
	t1 := forge.T1Data{ID: "a/b", Owner: "a", Name: "b", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", CommonAncestorSHA: "base"}}
	t2 := &forge.T2Data{Performed: true, CompareSource: "local_git", HeadSHA: "actual-tip", BaselineRepo: "up/repo", BaselineBranch: "main", UpstreamHeadSHA: "before", ComparedBranch: "main"}
	first := SnapshotFromForge(repo, t1, t2, 0, 2, now)
	first.Document = DocumentRecord{DocumentID: DocumentID(first.ForkKey()), ContentHash: "old", Body: "old", UpdatedAt: now}
	if err := s.UpsertSnapshot(ctx, first); err != nil {
		t.Fatal(err)
	}
	t2.UpstreamHeadSHA = "after"
	if err := s.UpsertSnapshot(ctx, SnapshotFromForge(repo, t1, t2, 0, 2, now)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM documents`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("old semantic document survived changed comparison baseline")
	}
	var head string
	if err := s.db.QueryRowContext(ctx, `SELECT head_sha FROM forks`).Scan(&head); err != nil {
		t.Fatal(err)
	}
	if head != "actual-tip" {
		t.Fatalf("explicit zero-ahead tip lost: %q", head)
	}
}

func TestRelatedOlderObservationCannotEraseNewer(t *testing.T) {
	for _, lateWrite := range []bool{false, true} {
		t.Run(map[bool]string{false: "invalidate", true: "old_snapshot"}[lateWrite], func(t *testing.T) {
			s, e := Open(filepath.Join(t.TempDir(), "store.db"))
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			ctx := context.Background()
			observed := time.Now().UTC()
			repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: observed, LastSeen: observed}
			makeSnap := func(head string, at time.Time) Snapshot {
				f := forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", DefaultBranch: "main", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/repo", CandidateRepo: "other/copy", CandidateHeadSHA: head, ObservedAt: at, VerifiedAt: at.Add(time.Hour)}}
				snap := SnapshotFromForge(repo, f, &forge.T2Data{Performed: true, CompareSource: "local_git", HeadSHA: head}, 1, 2, at)
				snap.Document = DocumentRecord{DocumentID: DocumentID(snap.ForkKey()), ContentHash: head, Body: head, UpdatedAt: at}
				return snap
			}
			old := makeSnap("older", observed)
			newer := makeSnap("newer", observed.Add(time.Second))
			old.T1.Relationship.VerifiedAt = newer.T1.Relationship.VerifiedAt.Add(time.Hour)
			if e = s.UpsertSnapshot(ctx, newer); e != nil {
				t.Fatal(e)
			}
			if lateWrite {
				e = s.UpsertSnapshot(ctx, old)
			} else {
				e = s.InvalidateRelated(ctx, "github", "github.com", "up", "repo", "other/copy", observed, nil)
			}
			if e != nil {
				t.Fatal(e)
			}
			got, e := s.LoadRepoSnapshot(ctx, "github", "github.com", "up", "repo")
			if e != nil {
				t.Fatal(e)
			}
			if got == nil || len(got.Forks) != 1 || got.Forks[0].T1.Relationship.CandidateHeadSHA != "newer" {
				t.Fatalf("newer related evidence lost after delayed operation: %+v", got)
			}
			var body string
			if e = s.db.QueryRowContext(ctx, `SELECT body FROM documents`).Scan(&body); e != nil || body != "newer" {
				t.Fatalf("newer derived document changed: %q %v", body, e)
			}
		})
	}
}

func TestRelatedDisproofSurvivesDeletionAndReopen(t *testing.T) {
	for _, saveFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "before_first_save", true: "after_save"}[saveFirst], func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "store.db")
			db, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			at := time.Now().UTC()
			ctx := t.Context()
			f := forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", ObservedAt: at, VerifiedAt: at}}
			snap := SnapshotFromForge(RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo"}, f, &forge.T2Data{Performed: true}, 1, 2, at)
			snap.Document = DocumentRecord{DocumentID: DocumentID(snap.ForkKey()), ContentHash: "old", Body: "disproven", UpdatedAt: at}
			if saveFirst {
				if err = db.UpsertSnapshot(ctx, snap); err != nil {
					t.Fatal(err)
				}
			}
			if err = db.InvalidateRelated(ctx, "github", "github.com", "up", "repo", "other/copy", at.Add(time.Second), nil); err != nil {
				t.Fatal(err)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			db, err = Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err = db.UpsertSnapshot(ctx, snap); err != nil {
				t.Fatal(err)
			}
			for _, table := range []string{"forks", "documents"} {
				var n int
				if err = db.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
					t.Fatalf("stale %s restored: %d %v", table, n, err)
				}
			}
			snap.T1.Relationship.ObservedAt = at.Add(2 * time.Second)
			if err = db.UpsertSnapshot(ctx, snap); err != nil {
				t.Fatal(err)
			}
			var n int
			if err = db.db.QueryRowContext(ctx, "SELECT count(*) FROM documents").Scan(&n); err != nil || n != 1 {
				t.Fatalf("fresh proof rejected: %d %v", n, err)
			}
		})
	}
}

func TestRelatedChangedWitnessInvalidationIsSpecific(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().UTC()
	ctx := t.Context()
	old := forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "old", ObservedAt: at, VerifiedAt: at}
	changed := old
	changed.CandidateHeadSHA = "new"
	changed.ObservedAt = at.Add(time.Second)
	f := forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &changed}
	snap := SnapshotFromForge(RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo"}, f, nil, 0, 1, at)
	if err = db.UpsertSnapshot(ctx, snap); err != nil {
		t.Fatal(err)
	}
	if err = db.InvalidateRelated(ctx, "github", "github.com", "up", "repo", "other/copy", at.Add(2*time.Second), &old); err != nil {
		t.Fatal(err)
	}
	got, err := db.LoadRepoSnapshot(ctx, "github", "github.com", "up", "repo")
	if err != nil || len(got.Forks) != 1 || got.Forks[0].T1.Relationship.CandidateHeadSHA != "new" {
		t.Fatalf("different witness lost: %+v %v", got, err)
	}
	// A later observation of the same superseded witness is still stale at the recheck.
	old.ObservedAt = at.Add(time.Second)
	snap.T1.Relationship = &old
	if err = db.UpsertSnapshot(ctx, snap); err != nil {
		t.Fatal(err)
	}
	got, err = db.LoadRepoSnapshot(ctx, "github", "github.com", "up", "repo")
	if err != nil || len(got.Forks) != 1 || got.Forks[0].T1.Relationship.CandidateHeadSHA != "new" {
		t.Fatalf("old witness restored: %+v %v", got, err)
	}
}

func TestRelatedWatermarkMigrationFromPublishedV8(t *testing.T) {
	old := historicalSchemaTestStore(t, 8)
	path := old.path
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.InvalidateRelated(t.Context(), "github", "github.com", "up", "repo", "other/copy", time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = db.db.QueryRowContext(t.Context(), "SELECT count(*) FROM related_invalidations").Scan(&n); err != nil || n != 1 {
		t.Fatalf("watermark migration failed: %d %v", n, err)
	}
}

func TestDelayedRelatedSnapshotPreservesNewerNativeComparison(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().UTC()
	repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo"}
	f := forge.T1Data{ID: "o/f", Owner: "o", Name: "f"}
	native := SnapshotFromForge(repo, f, &forge.T2Data{Performed: true, AheadCount: 5}, 5, 2, at.Add(time.Minute))
	f.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry", ObservedAt: at, VerifiedAt: at.Add(2 * time.Minute)}
	stale := SnapshotFromForge(repo, f, nil, 0, 1, at.Add(2*time.Minute))
	if err := db.UpsertSnapshots(t.Context(), []Snapshot{native, stale}); err != nil {
		t.Fatal(err)
	}
	got, err := db.LoadRepoSnapshot(t.Context(), "github", "github.com", "up", "repo")
	if err != nil || got == nil || len(got.Forks) != 1 || got.Forks[0].T1.IsRelated() || got.Forks[0].T2 == nil || got.Forks[0].T2.AheadCount != 5 {
		t.Fatalf("delayed related snapshot replaced newer native evidence: %+v %v", got, err)
	}
}

func TestRelatedInvalidationChecksAllCaseAliases(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	repo := RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: now, LastSeen: now}
	expected := forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateRepo: "other/copy", CandidateHeadSHA: "old", ObservedAt: now}
	for _, tc := range []struct {
		owner, name, head string
		at                time.Time
	}{
		{"Other", "Copy", "old", now},
		{"other", "copy", "old", now},
		{"OTHER", "copy", "old", now.Add(time.Minute)},
		{"other", "COPY", "different", now},
	} {
		proof := expected
		proof.CandidateHeadSHA, proof.ObservedAt = tc.head, tc.at
		f := forge.T1Data{ID: tc.owner + "/" + tc.name, Owner: tc.owner, Name: tc.name, Relationship: &proof}
		snap := SnapshotFromForge(repo, f, nil, 1, 1, tc.at)
		snap.Document = DocumentRecord{DocumentID: DocumentID(snap.ForkKey()), ContentHash: f.ID, Body: f.ID, UpdatedAt: tc.at}
		if err := s.UpsertSnapshot(t.Context(), snap); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertEmbeddings(t.Context(), []EmbeddingRecord{{
			DocumentID: snap.Document.DocumentID, Model: "fixture", Dim: 1, Vector: []byte{0, 0, 128, 63}, ContentHash: snap.Document.ContentHash, CreatedAt: tc.at,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	// Every alias must be searchable before invalidation. A missing vector
	// would otherwise make a stale search result invisible to the regression.
	if rows, err := s.SearchRows(t.Context(), "fixture", "up", "repo"); err != nil || len(rows) != 4 {
		t.Fatalf("seeded %d searchable aliases: %v", len(rows), err)
	}
	if err := s.InvalidateRelated(t.Context(), "github", "github.com", "up", "repo", "other/copy", now, &expected); err != nil {
		t.Fatal(err)
	}
	rows, err := s.SearchRows(t.Context(), "fixture", "up", "repo")
	// Search ordering is independent of which witnesses survived.
	searchable := make(map[string]bool, len(rows))
	for _, row := range rows {
		searchable[row.Fork] = true
	}
	if err != nil || len(rows) != 2 || !searchable["OTHER/copy"] || !searchable["other/COPY"] {
		t.Fatalf("expected only the newer and different witnesses in search, got %+v (%v)", rows, err)
	}
	var count, kept int
	if err := s.db.QueryRowContext(t.Context(), `SELECT COUNT(*),SUM(body IN ('OTHER/copy','other/COPY')) FROM documents`).Scan(&count, &kept); err != nil || count != 2 || kept != 2 {
		t.Fatalf("remaining documents %d, expected alias survivors %d, err=%v", count, kept, err)
	}
}
