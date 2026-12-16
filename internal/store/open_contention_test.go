package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenWaitsForABusyDatabase(t *testing.T) {
	t.Setenv("TURSO_DATABASE_URL", "")
	t.Setenv("TURSO_AUTH_TOKEN", "")
	// The first switch to WAL needs an exclusive lock even on an existing file.
	path := filepath.Join(t.TempDir(), "spoon.db")
	db, err := sql.Open("libsql", storeDSN(path, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE seed (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(t.Context(), "INSERT INTO seed VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	opened := make(chan error, 1)
	go func() {
		s, err := Open(path)
		if s != nil {
			s.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		t.Fatalf("Open returned while another writer held the initial lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("Open after lock release: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Open did not return after lock release")
	}
}
