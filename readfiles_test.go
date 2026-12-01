package crushdata

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMessagesEmptySession(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	messages, err := db.Messages(context.Background(), "no-such-session")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	if len(messages) != 0 {
		t.Fatalf("messages = %d, want 0", len(messages))
	}
}

func TestReadFiles(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	paths, err := db.ReadFiles(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("ReadFiles: %v", err)
	}

	if len(paths) != 1 || paths[0] != "/repo/main.go" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestReadFilesAbsentOnLegacySchema(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaLegacy)

	paths, err := db.ReadFiles(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("ReadFiles on legacy schema: %v", err)
	}

	if len(paths) != 0 {
		t.Fatalf("paths = %v, want none (table absent)", paths)
	}
}

// TestReadFilesFiltersEmptyPaths pins the documented behavior: ReadFiles
// removes empty-string paths Go-side via slices.DeleteFunc, so rows with
// an empty path column do not appear in the result. Distinct read_at values
// double as the ordering pin: rows come back most recently read first.
func TestReadFilesFiltersEmptyPaths(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(
			t,
			db,
			"session-with-empty-paths",
			"",
			"Has empty paths",
			1,
			fixtureBase,
			fixtureBase,
		)

		for _, row := range []struct {
			path   string
			readAt int64
		}{
			{path: "", readAt: fixtureBase + 1},
			{path: "/repo/a.go", readAt: fixtureBase + 2},
			{path: "", readAt: fixtureBase + 3},
			{path: "/repo/b.go", readAt: fixtureBase + 4},
			{path: "", readAt: fixtureBase + 5},
		} {
			if _, err := db.ExecContext(
				context.Background(),
				`INSERT INTO read_files (session_id, path, read_at) VALUES (?, ?, ?)`,
				"session-with-empty-paths", row.path, row.readAt,
			); err != nil {
				t.Fatal(err)
			}
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	paths, err := db.ReadFiles(context.Background(), "session-with-empty-paths")
	if err != nil {
		t.Fatalf("ReadFiles: %v", err)
	}

	if len(paths) != 2 {
		t.Fatalf("paths = %v, want 2 (empty paths filtered)", paths)
	}

	// b.go was read last (fixtureBase+4), so it leads the result.
	if paths[0] != "/repo/b.go" || paths[1] != "/repo/a.go" {
		t.Fatalf("paths = %v, want [/repo/b.go /repo/a.go] (most recently read first)", paths)
	}
}
