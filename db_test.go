package crushdata

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOpenCurrentSchema(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	if got := db.Schema(); !got.SessionsCost || !got.SessionsParentSessionID || !got.SessionsTodos ||
		!got.MessagesModel || !got.MessagesProvider || !got.MessagesFinishedAt || !got.ReadFilesTable {
		t.Fatalf("Schema = %+v, want all capabilities on the current schema", got)
	}

	if len(db.Schema().MissingColumns()) != 0 {
		t.Fatalf("MissingColumns = %v, want none", db.Schema().MissingColumns())
	}

	if len(db.Schema().MissingCapabilities()) != 0 {
		t.Fatalf("MissingCapabilities = %v, want none", db.Schema().MissingCapabilities())
	}
}

func TestOpenSQLitePragmas(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()

	var busyTimeout int

	if err := db.handle.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}

	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}

	var queryOnly int

	if err := db.handle.QueryRowContext(ctx, "PRAGMA query_only").Scan(&queryOnly); err != nil {
		t.Fatalf("read query_only: %v", err)
	}

	if queryOnly != 1 {
		t.Fatalf("query_only = %d, want 1", queryOnly)
	}

	if _, err := db.handle.ExecContext(ctx, "CREATE TABLE must_fail (id TEXT)"); err == nil {
		t.Fatal("write through the read-only handle unexpectedly succeeded")
	}
}

func TestOpenLegacySchema(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaLegacy)

	schema := db.Schema()
	if schema.SessionsCost || schema.SessionsParentSessionID || schema.SessionsChannel ||
		schema.MessagesPrismModelID || schema.MessagesPrismModelName ||
		schema.MessagesPrismHypercreditSavings || schema.MessagesPrismDollarSavings ||
		schema.MessagesModelName ||
		schema.MessagesModel || schema.MessagesProvider || schema.MessagesFinishedAt || schema.ReadFilesTable {
		t.Fatalf("Schema = %+v, want all capabilities off on the legacy schema", schema)
	}

	want := []string{
		"sessions.cost",
		"sessions.parent_session_id",
		"sessions.summary_message_id",
		"sessions.channel",
		"messages.model",
		"messages.provider",
		"messages.model_name",
		"messages.finished_at",
		"messages.is_summary_message",
		"messages.prism_model_id",
		"messages.prism_model_name",
		"messages.prism_hypercredit_savings",
		"messages.prism_dollar_savings",
	}
	got := schema.MissingColumns()

	if len(got) != len(want) {
		t.Fatalf("MissingColumns = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("MissingColumns = %v, want %v", got, want)
		}
	}

	wantCapabilities := append(slices.Clone(want), "read_files")
	gotCapabilities := schema.MissingCapabilities()

	if !slices.Equal(gotCapabilities, wantCapabilities) {
		t.Fatalf("MissingCapabilities = %v, want %v", gotCapabilities, wantCapabilities)
	}
}

func TestSchemaMissingCapabilities(t *testing.T) {
	t.Parallel()

	full := Schema{
		SessionsCost:                    true,
		SessionsParentSessionID:         true,
		SessionsTodos:                   true,
		SessionsSummaryMessageID:        true,
		SessionsChannel:                 true,
		MessagesModel:                   true,
		MessagesProvider:                true,
		MessagesModelName:               true,
		MessagesFinishedAt:              true,
		MessagesIsSummaryMessage:        true,
		MessagesPrismModelID:            true,
		MessagesPrismModelName:          true,
		MessagesPrismHypercreditSavings: true,
		MessagesPrismDollarSavings:      true,
		ReadFilesTable:                  true,
	}
	if got := full.MissingCapabilities(); len(got) != 0 {
		t.Fatalf("MissingCapabilities = %v, want none", got)
	}

	columnsOnly := full

	columnsOnly.ReadFilesTable = false
	if got, want := columnsOnly.MissingCapabilities(), []string{"read_files"}; !slices.Equal(got, want) {
		t.Fatalf("MissingCapabilities = %v, want %v", got, want)
	}

	var empty Schema

	wantAll := []string{
		"sessions.cost",
		"sessions.parent_session_id",
		"sessions.todos",
		"sessions.summary_message_id",
		"sessions.channel",
		"messages.model",
		"messages.provider",
		"messages.model_name",
		"messages.finished_at",
		"messages.is_summary_message",
		"messages.prism_model_id",
		"messages.prism_model_name",
		"messages.prism_hypercredit_savings",
		"messages.prism_dollar_savings",
		"read_files",
	}
	if got := empty.MissingCapabilities(); !slices.Equal(got, wantAll) {
		t.Fatalf("MissingCapabilities = %v, want %v", got, wantAll)
	}
}

func TestOpenMissingDataDir(t *testing.T) {
	t.Parallel()

	_, err := Open(filepath.Join(t.TempDir(), "does-not-exist"))
	if !errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("err = %v, want ErrDatabaseNotFound", err)
	}
}

func TestOpenEmptyDataDir(t *testing.T) {
	t.Parallel()

	_, err := Open(t.TempDir())
	if !errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("err = %v, want ErrDatabaseNotFound", err)
	}
}

func TestOpenEmptyDatabaseFile(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, DBName), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Open(dataDir)
	if !errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("err = %v, want ErrDatabaseNotFound", err)
	}
}

func TestOpenDatabaseIsDirectory(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, DBName), 0o750); err != nil {
		t.Fatal(err)
	}

	_, err := Open(dataDir)
	if !errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("err = %v, want ErrDatabaseNotFound", err)
	}
}

func TestOpenEmptyDataDirArgument(t *testing.T) {
	t.Parallel()

	if _, err := Open(""); err == nil {
		t.Fatal("err = nil, want error for empty dataDir")
	}
}

// TestOpenUnsupportedSchema feeds a foreign SQLite database and one missing
// the messages table; both must fail with ErrUnsupportedSchema.
func TestOpenUnsupportedSchema(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		create func(t *testing.T, dbPath string)
	}{
		{
			name: "foreign database",
			create: func(t *testing.T, dbPath string) {
				t.Helper()

				createRawDBAt(t, dbPath, "CREATE TABLE unrelated (id TEXT)")
			},
		},
		{
			name: "sessions only",
			create: func(t *testing.T, dbPath string) {
				t.Helper()

				createRawDBAt(t, dbPath, `CREATE TABLE sessions (id TEXT PRIMARY KEY)`)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dataDir := t.TempDir()
			dbPath := filepath.Join(dataDir, DBName)
			tt.create(t, dbPath)

			db, err := Open(dataDir)
			if !errors.Is(err, ErrUnsupportedSchema) {
				t.Fatalf("err = %v, want ErrUnsupportedSchema", err)
			}

			if db != nil {
				t.Fatal("db != nil on failure")
			}
		})
	}
}

// TestOpenContextCanceled proves a canceled context surfaces as
// context.Canceled from the probes — not as a misleading
// ErrUnsupportedSchema for a perfectly valid database.
func TestOpenContextCanceled(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := OpenContext(ctx, dataDir)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// TestOpenContextParityWithOpen pins the delegation contract: OpenContext
// with a live context behaves exactly like Open.
func TestOpenContextParityWithOpen(t *testing.T) {
	t.Parallel()

	dataDir := fixtureDataDir(t)

	viaOpen, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = viaOpen.Close() }()

	viaContext, err := OpenContext(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = viaContext.Close() }()

	if viaContext.Path() != viaOpen.Path() {
		t.Fatalf("Path = %q, want %q", viaContext.Path(), viaOpen.Path())
	}

	if viaContext.Schema() != viaOpen.Schema() {
		t.Fatalf("Schema = %+v, want %+v", viaContext.Schema(), viaOpen.Schema())
	}
}

// TestOpenCorruptDatabaseIsNotUnsupportedSchema pins the strictness contract:
// a file that passes the existence checks but is not a SQLite database fails
// with a probe error, distinct from both ErrDatabaseNotFound and
// ErrUnsupportedSchema (which is reserved for genuine, readable schemas that
// predate the required tables).
func TestOpenCorruptDatabaseIsNotUnsupportedSchema(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dataDir, DBName),
		[]byte("this is definitely not a sqlite database, not even close"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := Open(dataDir)
	if err == nil {
		t.Fatal("err = nil, want probe failure")
	}

	if errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("err = %v, want a probe error, not ErrDatabaseNotFound", err)
	}

	if errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("err = %v, want a probe error, not ErrUnsupportedSchema", err)
	}
}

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
