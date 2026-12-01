package crushdata

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // register the "sqlite" driver for fixture creation
)

// Schema variants exercised across the suite. Crush adds columns in
// migrations; every read must work on both shapes.
type schemaVariant string

const (
	// schemaCurrent mirrors the schema shipped by recent Crush versions.
	schemaCurrent schemaVariant = "current"

	// schemaLegacy predates the cost, parent_session_id, model, provider,
	// and finished_at migrations — the oldest databases in the wild.
	schemaLegacy schemaVariant = "legacy"
)

const currentSchemaDDL = `
	-- mirrors the schema of the pinned upstream release; guarded against the
	-- generated snapshot docs/storage-schema-v0.104.0.sql by
	-- TestFixtureSchemaMatchesUpstreamSnapshot (column sets must match;
	-- indexes/triggers/CHECK constraints are intentionally omitted — fixtures
	-- control their own timestamps, so upstream's update triggers must not fire)
	CREATE TABLE sessions (
		id TEXT PRIMARY KEY,
		parent_session_id TEXT,
		title TEXT NOT NULL,
		message_count INTEGER NOT NULL DEFAULT 0,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		completion_tokens INTEGER NOT NULL DEFAULT 0,
		cost REAL NOT NULL DEFAULT 0.0,
		updated_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		todos TEXT,
		summary_message_id TEXT,
		channel TEXT
	);
	CREATE TABLE messages (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		role TEXT NOT NULL,
		parts TEXT NOT NULL DEFAULT '[]',
		model TEXT,
		provider TEXT,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		finished_at INTEGER,
		is_summary_message INTEGER DEFAULT 0 NOT NULL,
		prism_model_id TEXT,
		prism_model_name TEXT,
		prism_hypercredit_savings REAL,
		prism_dollar_savings REAL,
		model_name TEXT
	);
	CREATE TABLE read_files (
		session_id TEXT NOT NULL,
		path TEXT NOT NULL,
		read_at INTEGER NOT NULL
	);
	CREATE TABLE files (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		path TEXT NOT NULL,
		content TEXT NOT NULL,
		version INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE mcp_disabled_servers (
		name TEXT PRIMARY KEY
	);
	CREATE TABLE mcp_enabled_servers (
		name TEXT PRIMARY KEY
	);
	CREATE TABLE disabled_skills (
		name TEXT PRIMARY KEY
	);
	CREATE TABLE enabled_skills (
		name TEXT PRIMARY KEY
	);
`

const legacySchemaDDL = `
	CREATE TABLE sessions (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		message_count INTEGER NOT NULL DEFAULT 0,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		completion_tokens INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		todos TEXT
	);
	CREATE TABLE messages (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		role TEXT NOT NULL,
		parts TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
`

// createDBAt creates a Crush database of the requested variant at an exact
// path. The connection is closed before returning so read-only opens see a
// quiescent file.
func createDBAt(tb testing.TB, dbPath string, variant schemaVariant, seed func(db *sql.DB)) {
	tb.Helper()

	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		tb.Fatal(err)
	}

	handle, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		tb.Fatal(err)
	}

	handle.SetMaxOpenConns(1)

	ddl := currentSchemaDDL
	if variant == schemaLegacy {
		ddl = legacySchemaDDL
	}

	if _, err := handle.ExecContext(context.Background(), ddl); err != nil {
		_ = handle.Close()

		tb.Fatal(err)
	}

	if seed != nil {
		seed(handle)
	}

	if err := handle.Close(); err != nil {
		tb.Fatal(err)
	}
}

// openWritable opens a writable throwaway connection used by tests to build
// fixtures. The caller must close the handle.
func openWritable(t *testing.T, dbPath string) *sql.DB {
	t.Helper()

	handle, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}

	handle.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = handle.Close() })

	return handle
}

// insertSession inserts one session row on the current schema.
func insertSession(
	tb testing.TB,
	db *sql.DB,
	id, parentID, title string,
	messageCount int,
	createdAt, updatedAt int64,
) {
	tb.Helper()

	_, err := db.ExecContext(
		context.Background(),
		`INSERT INTO sessions (id, parent_session_id, title, message_count, prompt_tokens, completion_tokens, cost, updated_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id,
		nullable(parentID),
		title,
		messageCount,
		0,
		0,
		0.0,
		updatedAt,
		createdAt,
	)
	if err != nil {
		tb.Fatal(err)
	}
}

// insertMessage inserts one message row with model/provider on the current
// schema. model/provider may be "" for NULL.
func insertMessage(
	tb testing.TB,
	db *sql.DB,
	id, sessionID, role, parts, model, provider string,
	createdAt int64,
) {
	tb.Helper()

	_, err := db.ExecContext(context.Background(),
		`INSERT INTO messages (id, session_id, role, parts, model, provider, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, sessionID, role, parts, nullable(model), nullable(provider), createdAt, createdAt,
	)
	if err != nil {
		tb.Fatal(err)
	}
}

// nullable maps "" to SQL NULL, the shape Crush writes for absent values.
func nullable(value string) any {
	if value == "" {
		return nil
	}

	return value
}

// seedFixtures mirrors a realistic session: a root conversation with agent,
// read, write, bash, reasoning, and shell-command parts plus a sub-agent
// child session. Timestamps are unix seconds.
const fixtureBase = int64(1785585600) // 2026-08-04 ~12:00 UTC

// fixtureModel is the model name stamped on assistant messages in the
// standard fixture.
const fixtureModel = "minimax/minimax-m3"
