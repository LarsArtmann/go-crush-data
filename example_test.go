package crushdata

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite" // the driver the examples use to build throwaway fixtures
)

// setupExampleData creates a throwaway data directory holding a minimal
// crush.db (sessions + messages only — the shape of an old Crush version)
// with two sessions and one message, plus a projects.json registry pointing
// at it. It returns the registry directory to pass as DiscoverOptions
// .GlobalDataDir.
//
// Real programs skip all of this: Crush has already written both files and
// discovery finds them via GlobalDataDir.
func setupExampleData() string {
	root, err := os.MkdirTemp("", "crushdata-example")
	if err != nil {
		panic(err)
	}

	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		panic(err)
	}

	db, err := sql.Open("sqlite", "file:"+filepath.Join(dataDir, DBName))
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	for _, statement := range []string{
		`CREATE TABLE sessions (
			id TEXT PRIMARY KEY, title TEXT NOT NULL,
			message_count INTEGER NOT NULL DEFAULT 0,
			prompt_tokens INTEGER NOT NULL DEFAULT 0,
			completion_tokens INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL, created_at INTEGER NOT NULL, todos TEXT)`,
		`CREATE TABLE messages (
			id TEXT PRIMARY KEY, session_id TEXT NOT NULL, role TEXT NOT NULL,
			parts TEXT NOT NULL DEFAULT '[]',
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`INSERT INTO sessions VALUES
			('s1', 'Refactor the collector', 1, 120, 80, 1785585700, 1785585600, NULL),
			('s2', 'Write the README',      0,   0,  0, 1785585900, 1785585800, NULL)`,
		`INSERT INTO messages VALUES
			('m1', 's1', 'user',
			 '[{"type":"text","data":{"text":"List the fixtures."}}]',
			 1785585600, 1785585600)`,
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			panic(err)
		}
	}

	globalDir := filepath.Join(root, "global")
	registry := `{"projects":[{` +
		`"path":"/home/me/project",` +
		`"data_dir":` + jsonString(dataDir) + `,` +
		`"last_accessed":"2026-08-04T12:00:00Z"}]}`

	if err := os.MkdirAll(globalDir, 0o750); err != nil {
		panic(err)
	}

	if err := os.WriteFile(filepath.Join(globalDir, RegistryName), []byte(registry), 0o600); err != nil {
		panic(err)
	}

	return globalDir
}

// TestJSONString pins the fixture helper's backslash escaping: a Windows
// data dir must render as a valid JSON string, or every registry fixture
// built with one becomes unparseable (the bug class that broke the v0.2.0
// Windows leg).
func TestJSONString(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{in: "/home/me/project", want: `"/home/me/project"`},
		{in: `C:\Users\me\AppData`, want: `"C:\\Users\\me\\AppData"`},
		{in: `\\server\share`, want: `"\\\\server\\share"`},
	}

	for _, tt := range tests {
		if got := jsonString(tt.in); got != tt.want {
			t.Errorf("jsonString(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

// ExampleDiscoverProjects lists every project Crush knows about.
func ExampleDiscoverProjects() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	for _, project := range projects {
		fmt.Printf("%s -> %s\n", project.Path, filepath.Base(project.DataDir))
		fmt.Printf("last used %s\n", project.LastAccessed.Format(time.DateOnly))
	}

	// Output:
	// /home/me/project -> data
	// last used 2026-08-04
}

// ExampleDB_Sessions opens a database read-only and lists its sessions,
// newest activity first.
func ExampleDB_Sessions() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	// Old databases report the columns they lack; warn or degrade gracefully.
	for _, missing := range db.Schema().MissingColumns() {
		fmt.Printf("note: %s absent, some fields will be zero\n", missing)
	}

	sessions, err := db.Sessions(context.Background(), SessionFilter{})
	if err != nil {
		panic(err)
	}

	for _, session := range sessions {
		fmt.Printf("%s %q (%d messages)\n", session.ID, session.Title, session.MessageCount)
	}

	// Output:
	// note: sessions.cost absent, some fields will be zero
	// note: sessions.parent_session_id absent, some fields will be zero
	// note: sessions.summary_message_id absent, some fields will be zero
	// note: sessions.channel absent, some fields will be zero
	// note: messages.model absent, some fields will be zero
	// note: messages.provider absent, some fields will be zero
	// note: messages.model_name absent, some fields will be zero
	// note: messages.finished_at absent, some fields will be zero
	// note: messages.is_summary_message absent, some fields will be zero
	// note: messages.prism_model_id absent, some fields will be zero
	// note: messages.prism_model_name absent, some fields will be zero
	// note: messages.prism_hypercredit_savings absent, some fields will be zero
	// note: messages.prism_dollar_savings absent, some fields will be zero
	// s2 "Write the README" (0 messages)
	// s1 "Refactor the collector" (1 messages)
}

// ExampleDB_Messages walks one session's messages and switches on the
// decoded part types.
func ExampleDB_Messages() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	messages, err := db.Messages(context.Background(), "s1")
	if err != nil {
		panic(err)
	}

	for _, message := range messages {
		fmt.Printf("[%s] %s\n", message.Role, message.ID)

		for _, part := range message.Parts {
			switch typed := part.(type) {
			case TextPart:
				fmt.Printf("  text: %s\n", typed.Text)
			case ToolCallPart:
				fmt.Printf("  tool call: %s\n", typed.Name)
			case ToolResultPart:
				fmt.Printf("  tool result for %s (error: %v)\n", typed.Name, typed.IsError)
			case ReasoningPart:
				fmt.Printf("  reasoning: %d bytes\n", len(typed.Thinking))
			default:
				fmt.Printf("  other part: %T\n", part)
			}
		}
	}

	// Output:
	// [user] m1
	//   text: List the fixtures.
}

// ExampleDB_IterMessages streams a session's messages one at a time, for
// sessions too large to materialize as a single slice.
func ExampleDB_IterMessages() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	for message, err := range db.IterMessages(context.Background(), "s1") {
		if err != nil {
			panic(err)
		}

		fmt.Printf("[%s] %s\n", message.Role, message.ID)
	}

	// Output:
	// [user] m1
}

// ExampleDB_MessagesSince reads a session incrementally: the whole history
// from cursor 0, then only what a later poll appended past the newest rowid.
// This is the tail pattern — persist the last RowID you handled and resume
// from it.
func ExampleDB_MessagesSince() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	// Cursor 0 reads the session from the start.
	history, err := db.MessagesSince(context.Background(), "s1", 0)
	if err != nil {
		panic(err)
	}

	fmt.Printf("%d message(s) of history\n", len(history))

	// A poller that starts now holds the newest rowid instead of replaying
	// the history, then streams whatever Crush appends past it.
	cursor, err := db.LastMessageRowID(context.Background(), "s1")
	if err != nil {
		panic(err)
	}

	polled := 0

	for message, err := range db.IterMessagesSince(context.Background(), "s1", cursor) {
		if err != nil {
			panic(err)
		}

		polled++

		cursor = message.RowID // persist this: where the next poll resumes
	}

	fmt.Printf("%d row(s) appended, cursor now %d\n", polled, cursor)

	// Output:
	// 1 message(s) of history
	// 0 row(s) appended, cursor now 1
}

// ExampleDB_Stats aggregates one calendar day of activity.
func ExampleDB_Stats() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleData(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	day := time.Unix(1785585600, 0).UTC()

	stats, err := db.Stats(context.Background(), StatsFilter{Day: day})
	if err != nil {
		panic(err)
	}

	fmt.Printf("%d sessions, %d messages, %d prompt tokens\n",
		stats.SessionCount, stats.MessageCount, stats.PromptTokens)

	for hour, count := range stats.HourHistogram {
		if count > 0 {
			fmt.Printf("%02d:00 %d session(s)\n", hour, count)
		}
	}

	// Output:
	// 2 sessions, 1 messages, 120 prompt tokens
	// 12:00 2 session(s)
}

// setupExampleDataCurrent creates a throwaway data directory with a current-
// schema crush.db (all columns + read_files table) containing a root
// session, one child subagent, and two read-file entries. It returns the
// registry directory for DiscoverOptions.GlobalDataDir.
func setupExampleDataCurrent() string {
	root, err := os.MkdirTemp("", "crushdata-example")
	if err != nil {
		panic(err)
	}

	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		panic(err)
	}

	db, err := sql.Open("sqlite", "file:"+filepath.Join(dataDir, DBName))
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	for _, statement := range []string{
		`CREATE TABLE sessions (
			id TEXT PRIMARY KEY, parent_session_id TEXT, title TEXT NOT NULL,
			message_count INTEGER NOT NULL DEFAULT 0,
			prompt_tokens INTEGER NOT NULL DEFAULT 0,
			completion_tokens INTEGER NOT NULL DEFAULT 0,
			cost REAL NOT NULL DEFAULT 0.0,
			updated_at INTEGER NOT NULL, created_at INTEGER NOT NULL, todos TEXT)`,
		`CREATE TABLE messages (
			id TEXT PRIMARY KEY, session_id TEXT NOT NULL, role TEXT NOT NULL,
			parts TEXT NOT NULL DEFAULT '[]', model TEXT, provider TEXT,
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, finished_at INTEGER)`,
		`CREATE TABLE read_files (
			session_id TEXT NOT NULL, path TEXT NOT NULL, read_at INTEGER NOT NULL)`,
		`INSERT INTO sessions VALUES
			('root', NULL, 'Main conversation', 1, 100, 50, 0.01, 1785585700, 1785585600, NULL),
			('child$$tool_1', 'root', 'Explore subagent', 1, 200, 100, 0.02, 1785585800, 1785585650, NULL)`,
		`INSERT INTO read_files VALUES
			('root', '/repo/main.go', 1785585600),
			('root', '/repo/util.go', 1785585650)`,
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			panic(err)
		}
	}

	globalDir := filepath.Join(root, "global")
	registry := `{"projects":[{` +
		`"path":"/home/me/project",` +
		`"data_dir":` + jsonString(dataDir) + `,` +
		`"last_accessed":"2026-08-04T12:00:00Z"}]}`

	if err := os.MkdirAll(globalDir, 0o750); err != nil {
		panic(err)
	}

	if err := os.WriteFile(filepath.Join(globalDir, RegistryName), []byte(registry), 0o600); err != nil {
		panic(err)
	}

	return globalDir
}

// ExampleDB_AgentGraph builds the subagent tree below a root session and
// walks it in preorder (root first, each subtree ordered by creation time).
func ExampleDB_AgentGraph() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleDataCurrent(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	graph, err := db.AgentGraph(context.Background(), "root")
	if err != nil {
		panic(err)
	}

	for _, node := range graph.Nodes {
		fmt.Printf("depth %d: %s\n", node.Depth, node.Session.Title)
	}

	// Output:
	// depth 0: Main conversation
	// depth 1: Explore subagent
}

// ExampleDB_ReadFiles lists the files a session read during its conversation,
// most recently read first.
func ExampleDB_ReadFiles() {
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: setupExampleDataCurrent(),
	})
	if err != nil {
		panic(err)
	}

	db, err := Open(projects[0].DataDir)
	if err != nil {
		panic(err)
	}

	defer func() { _ = db.Close() }()

	paths, err := db.ReadFiles(context.Background(), "root")
	if err != nil {
		panic(err)
	}

	for _, path := range paths {
		fmt.Println(path)
	}

	// Output:
	// /repo/util.go
	// /repo/main.go
}

// ExampleDecodeTodos turns a session's raw Todos column into typed values.
func ExampleDecodeTodos() {
	raw := jsontext.Value(
		`[{"content":"Ship v0.3","status":"completed","active_form":"Shipping v0.3"},{"content":"Update the docs","status":"in_progress","active_form":"Updating the docs"}]`,
	)

	todos, err := DecodeTodos(raw)
	if err != nil {
		panic(err)
	}

	for _, todo := range todos {
		fmt.Printf("%s: %s\n", todo.Status, todo.Content)
	}

	// Output:
	// completed: Ship v0.3
	// in_progress: Update the docs
}
