package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

// InvalidateRelated removes disproven membership, never a native fork or a
// transient verification failure. Callers pass only authoritative outcomes.
func (s *Store) InvalidateRelated(ctx context.Context, provider, host, owner, name, candidate string, observedAt time.Time, expected *forge.RelationshipEvidence) error {
	if observedAt.IsZero() {
		return fmt.Errorf("related invalidation requires an observation time")
	}
	evidenceKey, err := relationshipKey(expected)
	if err != nil {
		return err
	}
	tx, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	repoKey := RepoKey(provider, host, owner, name)
	if _, err := tx.ExecContext(ctx, `INSERT INTO related_invalidations(repo_key,candidate,evidence_key,observed_at_ns) VALUES(?,?,?,?) ON CONFLICT(repo_key,candidate,evidence_key) DO UPDATE SET observed_at_ns=max(observed_at_ns,excluded.observed_at_ns)`, repoKey, strings.ToLower(candidate), evidenceKey, observedAt.UnixNano()); err != nil {
		return err
	}
	keys, err := disprovenRelatedKeys(ctx, tx, repoKey, candidate, observedAt, expected)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := clearRelatedEvidenceTx(ctx, tx, repoKey, key); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM forks WHERE fork_key=?`, key); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Fork keys retain API casing. Check every alias before mutating the table.
func disprovenRelatedKeys(ctx context.Context, tx *wtx, repoKey, candidate string, observedAt time.Time, expected *forge.RelationshipEvidence) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT fork_key,t1_json FROM forks WHERE repo_key=? AND lower(owner || '/' || name)=? AND json_extract(NULLIF(t1_json,''), '$.relationship.kind')='shared_ancestry'`, repoKey, strings.ToLower(candidate))
	if err != nil {
		return nil, fmt.Errorf("find related membership: %w", err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var current forge.T1Data
		if err := json.Unmarshal([]byte(raw), &current); err != nil {
			return nil, err
		}
		if relationshipObservedAt(current.Relationship).After(observedAt) || (expected != nil && !sameRelationship(expected, current.Relationship)) {
			continue
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func invalidateChangedRelatedTx(ctx context.Context, tx *wtx, repoKey, forkKey string, snap Snapshot) error {
	if snap.T1 == nil {
		return nil
	}
	var oldT1JSON, oldT2JSON string
	err := tx.QueryRowContext(ctx, `SELECT t1_json,t2_json FROM forks WHERE fork_key=?`, forkKey).Scan(&oldT1JSON, &oldT2JSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var old forge.T1Data
	if oldT1JSON != "" {
		if err := json.Unmarshal([]byte(oldT1JSON), &old); err != nil {
			return err
		}
	}
	if !old.IsRelated() && !snap.T1.IsRelated() {
		return nil
	}
	same := sameRelationship(old.Relationship, snap.T1.Relationship)
	if same && oldT2JSON != "" && snap.T2 != nil {
		var oldT2 forge.T2Data
		if err := json.Unmarshal([]byte(oldT2JSON), &oldT2); err != nil {
			return err
		}
		same = oldT2.BaselineRepo == snap.T2.BaselineRepo && oldT2.BaselineBranch == snap.T2.BaselineBranch &&
			oldT2.UpstreamHeadSHA == snap.T2.UpstreamHeadSHA && oldT2.HeadSHA == snap.T2.HeadSHA &&
			oldT2.ComparedBranch == snap.T2.ComparedBranch && oldT2.BaseSHA == snap.T2.BaseSHA
	}
	if same {
		return nil
	}
	return clearRelatedEvidenceTx(ctx, tx, repoKey, forkKey)
}

func sameRelationship(a, b *forge.RelationshipEvidence) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	// A new observation time is not a change to the compared Git evidence.
	x.VerifiedAt, y.VerifiedAt = time.Time{}, time.Time{}
	x.ObservedAt, y.ObservedAt = time.Time{}, time.Time{}
	return x == y
}

func relatedLineages(ctx context.Context, tx *wtx, repoKey string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT lineage_id FROM global_lineage WHERE origin_repo=? UNION SELECT lineage_id FROM lineage_occurrences WHERE repo_key=? UNION SELECT lineage_id FROM clusters WHERE repo_key=? AND lineage_id IS NOT NULL`, repoKey, repoKey, repoKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lineages []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		lineages = append(lineages, id)
	}
	return lineages, rows.Err()
}

func clearRelatedEvidenceTx(ctx context.Context, tx *wtx, repoKey, forkKey string) error {
	lineages, err := relatedLineages(ctx, tx, repoKey)
	if err != nil {
		return err
	}
	for _, id := range lineages {
		for _, q := range []string{`UPDATE clusters SET lineage_id=NULL WHERE lineage_id=?`, `DELETE FROM lineage_occurrences WHERE lineage_id=?`, `DELETE FROM global_lineage WHERE lineage_id=?`} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
	}
	for _, q := range []string{`DELETE FROM documents WHERE fork_key=?`, `DELETE FROM commits WHERE fork_key=?`, `DELETE FROM compare_files WHERE fork_key=?`, `DELETE FROM touched_units WHERE fork_key=?`, `UPDATE forks SET t2_json='', head_sha='', t2_fetched_at='' WHERE fork_key=?`} {
		if _, err := tx.ExecContext(ctx, q, forkKey); err != nil {
			return err
		}
	}
	for _, q := range []string{`DELETE FROM cluster_runs WHERE repo_key=?`, `DELETE FROM cluster_members WHERE repo_key=?`, `DELETE FROM clusters WHERE repo_key=?`, `DELETE FROM lineage_occurrences WHERE repo_key=?`} {
		if _, err := tx.ExecContext(ctx, q, repoKey); err != nil {
			return err
		}
	}
	return nil
}

func relationshipObservedAt(e *forge.RelationshipEvidence) time.Time {
	if e == nil {
		return time.Time{}
	}
	if !e.ObservedAt.IsZero() {
		return e.ObservedAt
	}
	return e.VerifiedAt
}

// A slow older scan must not replace evidence observed by a newer scan.
func staleRelatedSnapshotTx(ctx context.Context, tx *wtx, forkKey string, snap Snapshot) (bool, error) {
	if snap.T1 == nil {
		return false, nil
	}
	if snap.T1.IsRelated() {
		evidenceKey, err := relationshipKey(snap.T1.Relationship)
		if err != nil {
			return false, err
		}
		var cutoff int64
		repoKey := RepoKey(snap.Repo.Provider, snap.Repo.Host, snap.Repo.Owner, snap.Repo.Name)
		err = tx.QueryRowContext(ctx, `SELECT observed_at_ns FROM related_invalidations WHERE repo_key=? AND candidate=? AND evidence_key IN ('',?) ORDER BY observed_at_ns DESC LIMIT 1`, repoKey, strings.ToLower(snap.T1.Owner+"/"+snap.T1.Name), evidenceKey).Scan(&cutoff)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if err == nil && relationshipObservedAt(snap.T1.Relationship).UnixNano() <= cutoff {
			return true, nil
		}
	}
	var raw, updated string
	err := tx.QueryRowContext(ctx, `SELECT t1_json,updated_at FROM forks WHERE fork_key=? AND (? OR json_extract(NULLIF(t1_json,''), '$.relationship.kind')='shared_ancestry')`, forkKey, snap.T1.IsRelated()).Scan(&raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var old forge.T1Data
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &old); err != nil {
			return false, err
		}
	}
	observed := relationshipObservedAt(snap.T1.Relationship)
	if !old.IsRelated() {
		nativeAt, err := time.Parse(time.RFC3339Nano, updated)
		if err != nil {
			return false, fmt.Errorf("read native observation: %w", err)
		}
		return nativeAt.After(observed), nil
	}
	if !snap.T1.IsRelated() {
		observed = snap.Fork.UpdatedAt
	}
	return relationshipObservedAt(old.Relationship).After(observed), nil
}

// Persist negative observations without fabricating a fork or requiring an existing row.
var schemaV9 = []string{
	`CREATE TABLE IF NOT EXISTS related_invalidations (repo_key TEXT NOT NULL, candidate TEXT NOT NULL, evidence_key TEXT NOT NULL, observed_at_ns INTEGER NOT NULL, PRIMARY KEY (repo_key, candidate, evidence_key))`,
}

func relationshipKey(e *forge.RelationshipEvidence) (string, error) {
	if e == nil {
		return "", nil
	}
	copy := *e
	copy.ObservedAt, copy.VerifiedAt = time.Time{}, time.Time{}
	raw, err := json.Marshal(copy)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}
