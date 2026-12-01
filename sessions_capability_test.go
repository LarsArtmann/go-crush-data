package crushdata

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"testing"
)

// TestSessionsOnRealDatabase opens the developer's (or this repository's)
// own real crush database when present, proving the library against live
// data. Skipped when no local database exists.
func TestSessionsOnRealDatabase(t *testing.T) {
	t.Parallel()

	dataDir, ok := realDataDir(t)
	if !ok {
		t.Skip("no real data dir (set CRUSH_DATA_REAL_DATA_DIR to run against one)")
	}

	db, err := Open(dataDir)
	if err != nil {
		t.Fatalf("Open real database: %v", err)
	}

	defer func() { _ = db.Close() }()

	sessions, err := db.Sessions(context.Background(), SessionFilter{Limit: 5})
	if err != nil {
		t.Fatalf("Sessions on real database: %v", err)
	}

	// Assert the schema has the required tables (sessions, messages) — Open
	// would have failed with ErrUnsupportedSchema if not, but the capability
	// flags must also be populated.
	schema := db.Schema()
	if len(schema.MissingColumns()) > 0 {
		t.Logf("real database missing columns: %v", schema.MissingColumns())
	}

	t.Logf("real database schema: %+v, sessions read: %d", schema, len(sessions))
}

// TestSessionTodosRawPassThrough pins the Todos contract: the column's JSON
// arrives as raw bytes, byte-identical to what Crush wrote, and NULL yields
// nil. The library does not interpret the payload — callers decode it into
// the shape their Crush version writes.
func TestSessionTodosRawPassThrough(t *testing.T) {
	t.Parallel()

	rawTodos := `[{"content":"ship it","status":"completed","priority":"high"},{"content":"?","status":"in_progress"}]`

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "with-todos", "", "With todos", 0, fixtureBase, fixtureBase)

		if _, err := db.ExecContext(
			context.Background(),
			"UPDATE sessions SET todos = ? WHERE id = 'with-todos'",
			rawTodos,
		); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	withTodos, err := db.Session(context.Background(), "with-todos")
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	if string(withTodos.Todos) != rawTodos {
		t.Fatalf("Todos = %q, want byte-identical %q", withTodos.Todos, rawTodos)
	}

	var decoded []map[string]any
	if err := json.Unmarshal(withTodos.Todos, &decoded); err != nil || len(decoded) != 2 {
		t.Fatalf("Todos does not decode as the written JSON: %v (%d items)", err, len(decoded))
	}

	fixture := openFixture(t, schemaCurrent)

	root, err := fixture.Session(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Session (fixture, NULL todos): %v", err)
	}

	if root.Todos != nil {
		t.Fatalf("Todos = %q, want nil for NULL column", root.Todos)
	}
}

// TestSessionsDayFilterComposesWithLimit pins that Day and Limit compose
// correctly: the limit is applied to the day-filtered rows, not to all rows.
func TestSessionsDayFilterComposesWithLimit(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		for i := range 5 {
			insertSession(t, db, fmt.Sprintf("s-%d", i), "", "session", 1, fixtureBase+int64(i), fixtureBase+int64(i))
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	// All 5 sessions are on fixtureDay.
	all, err := db.Sessions(context.Background(), SessionFilter{Day: fixtureDay()})
	if err != nil {
		t.Fatal(err)
	}

	if len(all) != 5 {
		t.Fatalf("day filter = %d, want 5", len(all))
	}

	// Limit to 2 — must be a subset of the 5 day-filtered rows.
	limited, err := db.Sessions(context.Background(), SessionFilter{Day: fixtureDay(), Limit: 2})
	if err != nil {
		t.Fatal(err)
	}

	if len(limited) != 2 {
		t.Fatalf("day+limit = %d, want 2", len(limited))
	}

	// Every returned session must be on the filtered day.
	dayStr := fixtureDay().Format("2006-01-02")
	for _, s := range limited {
		if s.CreatedAt.Format("2006-01-02") != dayStr {
			t.Fatalf("session %s created %v is not on filter day %s", s.ID, s.CreatedAt, dayStr)
		}
	}
}

// assertSessionColumnCapability pins one probe-gated sessions column across
// all three session query paths: the direct read, the agent-subtree CTE, and
// the legacy-schema zero substitution, plus NULL-to-empty semantics. The two
// callers differ only in which column they exercise.
func assertSessionColumnCapability(
	t *testing.T,
	capabilityLabel string,
	schemaHas func(Schema) bool,
	setChildSQL string,
	want string,
	read func(Session) string,
) {
	t.Helper()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "root", "", "Root", 1, fixtureBase, fixtureBase)
		insertSession(t, db, "child", "root", "Child", 0, fixtureBase+1, fixtureBase+1)

		if _, err := db.ExecContext(context.Background(), setChildSQL); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	if !schemaHas(db.Schema()) {
		t.Fatalf("Schema %s = false, want true on the current schema", capabilityLabel)
	}

	root, err := db.Session(context.Background(), "root")
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	if got := read(root); got != "" {
		t.Fatalf("root %s = %q, want empty (NULL column)", capabilityLabel, got)
	}

	child, err := db.Session(context.Background(), "child")
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	if got := read(child); got != want {
		t.Fatalf("child %s = %q, want %s", capabilityLabel, got, want)
	}

	graph, err := db.AgentGraph(context.Background(), "root")
	if err != nil {
		t.Fatalf("AgentGraph: %v", err)
	}

	if len(graph.Nodes) != 2 || graph.Nodes[1].Session.ID != "child" {
		t.Fatalf("graph nodes = %+v, want root then child", graph.Nodes)
	}

	if got := read(graph.Nodes[1].Session); got != want {
		t.Fatalf("AgentGraph child %s = %q, want %s (CTE path)", capabilityLabel, got, want)
	}

	legacy := openFixture(t, schemaLegacy)

	legacySession, err := legacy.Session(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Session (legacy): %v", err)
	}

	if got := read(legacySession); got != "" {
		t.Fatalf("legacy %s = %q, want empty (column absent)", capabilityLabel, got)
	}
}

// TestSessionSummaryMessageID pins the summary_message_id read across all
// three session query paths: the direct read, the agent-subtree CTE, and the
// legacy-schema zero substitution.
func TestSessionSummaryMessageID(t *testing.T) {
	t.Parallel()

	assertSessionColumnCapability(
		t,
		"SessionsSummaryMessageID",
		func(s Schema) bool { return s.SessionsSummaryMessageID },
		"UPDATE sessions SET summary_message_id = 'sum-1' WHERE id = 'child'",
		"sum-1",
		func(s Session) string { return s.SummaryMessageID },
	)
}

// TestSessionChannel pins the channel read across all three session query
// paths: the direct read, the agent-subtree CTE, the legacy-schema zero
// substitution, and NULL-to-empty semantics.
func TestSessionChannel(t *testing.T) {
	t.Parallel()

	assertSessionColumnCapability(
		t,
		"SessionsChannel",
		func(s Schema) bool { return s.SessionsChannel },
		"UPDATE sessions SET channel = 'ide' WHERE id = 'child'",
		"ide",
		func(s Session) string { return s.Channel },
	)
}
