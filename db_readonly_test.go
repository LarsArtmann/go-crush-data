package crushdata

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

// fixtureDataDir creates a current-schema database and returns its data
// directory.
func fixtureDataDir(t *testing.T) string {
	t.Helper()

	dataDir := t.TempDir()
	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, nil)

	return dataDir
}

// createRawDBAt creates a SQLite database with arbitrary DDL.
func createRawDBAt(t *testing.T, dbPath, ddl string) {
	t.Helper()

	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	db := openWritable(t, dbPath)

	if _, err := db.ExecContext(context.Background(), ddl); err != nil {
		t.Fatal(err)
	}
}

// TestOpenIsReadOnly proves reads leave the database byte-identical: the
// SHA-256 of crush.db (plus any WAL/SHM sidecars) is unchanged after a full
// read pass.
func TestOpenIsReadOnly(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)
	path := db.Path()

	before := hashTree(t, path)

	if _, err := db.Sessions(context.Background(), SessionFilter{}); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Messages(context.Background(), "fixture-root"); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay()}); err != nil {
		t.Fatal(err)
	}

	_ = db.Close()

	if after := hashTree(t, path); before != after {
		t.Fatal("database bytes changed during read-only usage")
	}
}

// hashTree hashes crush.db plus its WAL and SHM sidecars, ignoring missing
// files.
func hashTree(t *testing.T, dbPath string) string {
	t.Helper()

	hash := sha256.New()

	for _, suffix := range []string{"", "-wal", "-shm"} {
		// reading the test's own fixture files
		data, err := os.ReadFile(dbPath + suffix)
		if err != nil {
			continue
		}

		hash.Write(data)
	}

	return string(hash.Sum(nil))
}
