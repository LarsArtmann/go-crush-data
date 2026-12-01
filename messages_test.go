package crushdata

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMessagesOrdersByInsertionOrder pins the rowid ordering contract:
// messages come back in the order Crush wrote them. The fixture half
// covers cross-second ordering; the tie half covers same-second groups,
// where the contract matters most — Crush message IDs are UUIDv4
// (random), so (created_at, id) would be deterministic but arbitrary
// within a second and could sort a tool_result before its tool_call.
// The tie IDs below sort in the exact reverse of insertion order, so
// the old (created_at, id) ordering would fail this test.
func TestMessagesOrdersByInsertionOrder(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	messages, err := db.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	if len(messages) != 11 {
		t.Fatalf("messages = %d, want 11", len(messages))
	}

	// m_future and m_user_2 share a created_at second; m_future was
	// inserted later, so insertion order puts it last even though its ID
	// sorts first.
	if messages[0].ID != "m_user" || messages[len(messages)-1].ID != "m_future" {
		t.Fatalf("order broken: first=%s last=%s", messages[0].ID, messages[len(messages)-1].ID)
	}

	tieIDs := []string{
		"ffffffff-ffff-4fff-bfff-ffffffffffff",
		"88888888-8888-4888-b888-888888888888",
		"11111111-1111-4111-b111-111111111111",
	}

	dataDir := t.TempDir()
	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(handle *sql.DB) {
		insertSession(t, handle, "s1", "", "Session", len(tieIDs), fixtureBase, fixtureBase)

		for _, id := range tieIDs {
			insertMessage(t, handle, id, "s1", "assistant", `[]`, "", "", fixtureBase)
		}
	})

	tieDB, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = tieDB.Close() }()

	tied, err := tieDB.Messages(context.Background(), "s1")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	if len(tied) != len(tieIDs) {
		t.Fatalf("same-second messages = %d, want %d", len(tied), len(tieIDs))
	}

	for i, id := range tieIDs {
		if tied[i].ID != id {
			t.Fatalf(
				"same-second messages[%d].ID = %s, want %s (insertion order, not ID order)",
				i,
				tied[i].ID,
				id,
			)
		}
	}
}

func TestMessagesFields(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	messages, err := db.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatal(err)
	}

	byID := map[string]Message{}
	for _, message := range messages {
		byID[message.ID] = message
	}

	assistant := byID["m_assistant_1"]
	if assistant.Role != RoleAssistant {
		t.Fatalf("role = %q, want assistant", assistant.Role)
	}

	if assistant.Model != "minimax/minimax-m3" {
		t.Fatalf("model = %q", assistant.Model)
	}

	if assistant.SessionID != "fixture-root" {
		t.Fatalf("SessionID = %q", assistant.SessionID)
	}

	if assistant.CreatedAt.Unix() != fixtureBase+1 {
		t.Fatalf("CreatedAt = %v", assistant.CreatedAt)
	}

	user := byID["m_user"]
	if user.Role != RoleUser || user.Model != "" {
		t.Fatalf("user message = %+v, want empty model", user)
	}

	if _, hasCall := partOf[ToolCallPart](assistant.Parts); !hasCall {
		t.Fatalf("assistant parts = %#v, want a ToolCallPart", assistant.Parts)
	}

	if _, hasFinish := partOf[FinishPart](user.Parts); !hasFinish {
		t.Fatalf("user parts = %#v, want a FinishPart", user.Parts)
	}
}

// TestMessagesFinishedAtPopulated pins the finished_at scan path: a non-NULL
// column yields the completion time, NULL yields the zero time.
func TestMessagesFinishedAtPopulated(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s", "", "Session", 2, fixtureBase, fixtureBase+10)
		insertMessage(t, db, "m-done", "s", "assistant", "[]", fixtureModel, "", fixtureBase+1)
		insertMessage(t, db, "m-open", "s", "assistant", "[]", fixtureModel, "", fixtureBase+2)

		if _, err := db.ExecContext(
			context.Background(),
			"UPDATE messages SET finished_at = ? WHERE id = 'm-done'",
			fixtureBase+7,
		); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	messages, err := db.Messages(context.Background(), "s")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	byID := map[string]Message{}
	for _, message := range messages {
		byID[message.ID] = message
	}

	done := byID["m-done"]
	if done.FinishedAt.Unix() != fixtureBase+7 {
		t.Fatalf("FinishedAt = %v, want %d", done.FinishedAt, fixtureBase+7)
	}

	// insertMessage writes updated_at = created_at; the scan must surface it.
	if done.UpdatedAt.Unix() != fixtureBase+1 {
		t.Fatalf("UpdatedAt = %v, want %d", done.UpdatedAt, fixtureBase+1)
	}

	if open := byID["m-open"]; !open.FinishedAt.IsZero() {
		t.Fatalf("FinishedAt = %v, want zero time for NULL column", open.FinishedAt)
	}
}

// partOf returns the first part of type T.
func partOf[T Part](parts []Part) (T, bool) {
	for _, part := range parts {
		if typed, ok := part.(T); ok {
			return typed, true
		}
	}

	var zero T

	return zero, false
}

func TestMessagesToleratesMalformedParts(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s1", "", "Session", 2, fixtureBase, fixtureBase+2)
		insertMessage(
			t,
			db,
			"m1",
			"s1",
			"assistant",
			`[{"type":"text","data":{"text":"ok"}}]`,
			"m",
			"p",
			fixtureBase,
		)
		insertMessage(t, db, "m2", "s1", "assistant", `{"broken"`, "m", "p", fixtureBase+1)
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	messages, err := db.Messages(context.Background(), "s1")
	if err != nil {
		t.Fatalf("Messages: %v (one malformed row must not fail the read)", err)
	}

	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}

	if messages[0].Parts == nil {
		t.Fatal("first message parts = nil, want decoded")
	}

	if messages[1].Parts != nil {
		t.Fatalf("malformed message parts = %#v, want nil", messages[1].Parts)
	}
}

// TestMessagesKeepsSiblingsAroundCorruptedPart pins the tolerant decode
// end to end: one corrupted tool_call among valid parts degrades to
// UnknownPart carrying the raw payload while its well-formed siblings
// survive, instead of the whole message's parts being dropped to nil.
func TestMessagesKeepsSiblingsAroundCorruptedPart(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s1", "", "Session", 1, fixtureBase, fixtureBase+1)
		insertMessage(t, db, "m1", "s1", "assistant", `[
			{"type":"text","data":{"text":"before"}},
			{"type":"tool_call","data":"flat"},
			{"type":"tool_result","data":{"tool_call_id":"c1","name":"read","content":"ok"}}
		]`, "m", "p", fixtureBase)
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	messages, err := db.Messages(context.Background(), "s1")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}

	parts := messages[0].Parts
	if len(parts) != 3 {
		t.Fatalf("parts = %#v, want 3 (text, degraded tool_call, tool_result)", parts)
	}

	if text, ok := parts[0].(TextPart); !ok || text.Text != "before" {
		t.Fatalf("parts[0] = %#v, want TextPart{before}", parts[0])
	}

	corrupted, ok := parts[1].(UnknownPart)
	if !ok || corrupted.Type != "tool_call" || string(corrupted.Data) != `"flat"` {
		t.Fatalf("parts[1] = %#v, want UnknownPart{tool_call} with raw payload", parts[1])
	}

	if result, ok := parts[2].(ToolResultPart); !ok || result.ToolCallID != "c1" ||
		result.Content != "ok" {
		t.Fatalf("parts[2] = %#v, want ToolResultPart{c1}", parts[2])
	}
}

func TestMessagesOnLegacySchema(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaLegacy)

	messages, err := db.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Messages on legacy schema: %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2 in fixture-root", len(messages))
	}

	childMessages, err := db.Messages(context.Background(), "m_child")
	if err != nil {
		t.Fatal(err)
	}

	if len(childMessages) != 1 {
		t.Fatalf("child messages = %d, want 1", len(childMessages))
	}

	for _, message := range append(messages, childMessages...) {
		if message.Model != "" || message.Provider != "" {
			t.Fatalf(
				"message %s = %+v, want empty model/provider (columns absent)",
				message.ID,
				message,
			)
		}

		if !message.FinishedAt.IsZero() {
			t.Fatalf(
				"message %s FinishedAt = %v, want zero (column absent)",
				message.ID,
				message.FinishedAt,
			)
		}
	}
}
