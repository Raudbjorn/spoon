package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Switching a database into WAL needs an exclusive lock. When another process
// holds a write lock, Open must wait for it (busy_timeout) rather than failing
// immediately, otherwise two spn runs starting together lose persistence.
func TestOpenWaitsForABusyDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spoon.db")

	// Materialise the file in the default (non-WAL) journal mode, so Open has
	// to perform the WAL switch that takes the exclusive lock.
	seed := openRawDB(t, path)
	if _, err := seed.ExecContext(ctx, "CREATE TABLE seed (id TEXT)"); err != nil {
		t.Fatal(err)
	}

	tx, err := seed.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO seed VALUES ('lock')"); err != nil {
		t.Fatal(err)
	}

	const hold = 200 * time.Millisecond
	opened := make(chan error, 1)
	go func() {
		s, err := Open(path)
		if s != nil {
			s.Close()
		}
		opened <- err
	}()

	time.Sleep(hold)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("Open must wait out a contended write lock, got: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Open did not return after the lock was released")
	}
}
