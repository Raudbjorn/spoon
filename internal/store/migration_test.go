package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func openRawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The migration runner must apply only the steps a database has not seen yet.
// This is the scenario of a future SchemaVersion bump: the tables from v1 are
// already present, so replaying the v1 statement would fail and destroy the
// user's database.
func TestMigrateAppliesOnlyPendingSteps(t *testing.T) {
	ctx := context.Background()
	db := openRawDB(t, filepath.Join(t.TempDir(), "spoon.db"))

	if err := migrate(ctx, db, migrations); err != nil {
		t.Fatal(err)
	}
	if got := userVersion(t, db); got != len(migrations) {
		t.Fatalf("user_version after initial migrate = %d, want %d", got, len(migrations))
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO repos VALUES ('k','github','github.com','o','r','t','t')`); err != nil {
		t.Fatal(err)
	}

	// A later release appends a step and bumps SchemaVersion.
	extended := append(append([]string{}, migrations...), `CREATE TABLE probe (id TEXT PRIMARY KEY);`)
	if err := migrate(ctx, db, extended); err != nil {
		t.Fatalf("migrating an existing database to a newer schema must apply only the new step, got: %v", err)
	}
	if got := userVersion(t, db); got != len(extended) {
		t.Errorf("user_version after second migrate = %d, want %d", got, len(extended))
	}

	var repos int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM repos").Scan(&repos); err != nil {
		t.Fatal(err)
	}
	if repos != 1 {
		t.Errorf("existing rows lost across migration: repos = %d, want 1", repos)
	}
}

// Re-running the same migration list must be a no-op.
func TestMigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openRawDB(t, filepath.Join(t.TempDir(), "spoon.db"))

	if err := migrate(ctx, db, migrations); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrations); err != nil {
		t.Fatalf("re-running migrate must be a no-op, got: %v", err)
	}
	if got := userVersion(t, db); got != len(migrations) {
		t.Errorf("user_version = %d, want %d", got, len(migrations))
	}
}

// A database written by a newer spoon must be refused, not downgraded.
func TestMigrateRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	db := openRawDB(t, filepath.Join(t.TempDir(), "spoon.db"))

	extended := append(append([]string{}, migrations...), `CREATE TABLE probe (id TEXT PRIMARY KEY);`)
	if err := migrate(ctx, db, extended); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrations); err == nil {
		t.Fatal("migrating down from a newer schema must fail")
	}
}
