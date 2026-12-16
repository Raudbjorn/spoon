package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// TouchedUnitRecord stores unit-level attribution (functions, rules, exports) for modified paths.
type TouchedUnitRecord struct {
	ForkKey       string
	Path          string
	PreviousPath  string // Read from the matching compare file, never written by UpsertTouchedUnits.
	BaseSHA       string
	HeadSHA       string
	Tier          int // 0 = hunk-context / AST, 1 = AST declaration diff
	UnitsJSON     string
	SkippedReason string
}

// UpsertTouchedUnits writes or updates touched unit records.
func (s *Store) UpsertTouchedUnits(ctx context.Context, units []TouchedUnitRecord) error {
	if len(units) == 0 {
		return nil
	}

	tx, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, u := range units {
		if err := upsertTouchedUnit(ctx, tx, u); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func upsertTouchedUnit(ctx context.Context, tx *wtx, u TouchedUnitRecord) error {
	const query = `INSERT INTO touched_units (
		fork_key, path, base_sha, head_sha, tier, units_json, skipped_reason
	) VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(fork_key, path, base_sha, head_sha, tier) DO UPDATE SET
		units_json = excluded.units_json,
		skipped_reason = excluded.skipped_reason`

	var skippedVal sql.NullString
	if u.SkippedReason != "" {
		skippedVal = sql.NullString{String: u.SkippedReason, Valid: true}
	}
	_, err := tx.ExecContext(ctx, query,
		u.ForkKey,
		u.Path,
		u.BaseSHA,
		u.HeadSHA,
		u.Tier,
		u.UnitsJSON,
		skippedVal,
	)
	if err != nil {
		return fmt.Errorf("upsert touched_unit %s/%s: %w", u.ForkKey, u.Path, err)
	}
	return nil
}

// GetTouchedUnits retrieves raw records, including historical tiers.
// Use GetComparisonUnits for evidence tied to a current comparison.
func (s *Store) GetTouchedUnits(ctx context.Context, forkKey string) ([]TouchedUnitRecord, error) {
	const query = `SELECT fork_key, path, '', base_sha, head_sha, tier, units_json, skipped_reason
		FROM touched_units WHERE fork_key = ? ORDER BY path ASC, tier ASC`

	return s.readUnits(ctx, forkKey, query, forkKey)
}

// GetComparisonUnits returns current tier 0 evidence without loading patch text.
// Invalidated comparisons retain files, so match the live T2 identity as well.
func (s *Store) GetComparisonUnits(ctx context.Context, forkKey, baseSHA, headSHA string) ([]TouchedUnitRecord, error) {
	if baseSHA == "" || headSHA == "" {
		return nil, nil
	}
	const query = `SELECT u.fork_key, u.path, c.previous_path, u.base_sha, u.head_sha, u.tier, u.units_json, u.skipped_reason
		FROM touched_units u JOIN compare_files c ON c.fork_key=u.fork_key AND c.path=u.path
		JOIN forks f ON f.fork_key=u.fork_key
		WHERE u.fork_key=? AND u.base_sha=? AND u.head_sha=? AND u.tier=0
		AND u.base_sha=json_extract(NULLIF(f.t2_json,''),'$.BaseSHA')
		AND u.head_sha=json_extract(NULLIF(f.t2_json,''),'$.HeadSHA')
		ORDER BY u.path`
	return s.readUnits(ctx, forkKey, query, forkKey, baseSHA, headSHA)
}

func (s *Store) readUnits(ctx context.Context, forkKey, query string, args ...any) ([]TouchedUnitRecord, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query touched_units %s: %w", forkKey, err)
	}
	defer rows.Close()

	var out []TouchedUnitRecord
	for rows.Next() {
		var u TouchedUnitRecord
		var skippedVal sql.NullString
		if err := rows.Scan(
			&u.ForkKey,
			&u.Path,
			&u.PreviousPath,
			&u.BaseSHA,
			&u.HeadSHA,
			&u.Tier,
			&u.UnitsJSON,
			&skippedVal,
		); err != nil {
			return nil, err
		}
		if skippedVal.Valid {
			u.SkippedReason = skippedVal.String
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Match the compare diff acquisition cap even for patches supplied by other sources.
const maxAnchorPatchBytes = 64 << 10

func storeAnchors(ctx context.Context, tx *wtx, forkKey string, t2 *forge.T2Data, f FileRecord) error {
	u := TouchedUnitRecord{
		ForkKey: forkKey, Path: forge.ValidUTF8(f.Path), BaseSHA: t2.BaseSHA, HeadSHA: t2.HeadSHA, UnitsJSON: "[]",
	}
	if f.PatchSource == unidiff.PatchSourceOversize || (f.Patch != nil && len(*f.Patch) > maxAnchorPatchBytes) {
		u.SkippedReason = unidiff.ErrOversizePatch.Error()
		return upsertTouchedUnit(ctx, tx, u)
	}
	var patch string
	if f.Patch != nil {
		patch = forge.ValidUTF8(*f.Patch)
	}
	hunks, err := unidiff.ParseHunks(patch, maxAnchorPatchBytes)
	if err != nil {
		u.SkippedReason = err.Error()
		return upsertTouchedUnit(ctx, tx, u)
	}

	type anchor struct {
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		OldStart int    `json:"oldStart"`
		NewStart int    `json:"newStart"`
	}
	var units []anchor
	added, removed := 0, 0
	for _, h := range hunks {
		before := added + removed
		for _, line := range h.Lines {
			switch line.Kind {
			case '+':
				added++
			case '-':
				removed++
			}
		}
		if added+removed == before {
			continue
		}
		name := unidiff.AnchorFor(h)
		if name == "" {
			u.SkippedReason = "missing or ambiguous hunk context"
			continue
		}
		units = append(units, anchor{name, "hunk-context", h.OldStart, h.NewStart})
	}
	if (f.Additions != 0 || f.Deletions != 0) && (added != f.Additions || removed != f.Deletions) {
		u.SkippedReason = "patch counts differ from comparison"
	} else if added == 0 && removed == 0 {
		u.SkippedReason = "no changed rows"
	} else if len(units) != 0 {
		data, err := json.Marshal(units)
		if err != nil {
			return fmt.Errorf("encode touched units: %w", err)
		}
		u.UnitsJSON = string(data)
	}
	return upsertTouchedUnit(ctx, tx, u)
}
