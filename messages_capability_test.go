package crushdata

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMessagesIsSummaryMessage pins the is_summary_message scan path on both
// read shapes (Messages and IterMessages share scanMessage) and the
// legacy-schema zero substitution.
func TestMessagesIsSummaryMessage(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s", "", "Session", 2, fixtureBase, fixtureBase+10)
		insertMessage(t, db, "m-plain", "s", "user", "[]", "", "", fixtureBase+1)
		insertMessage(t, db, "m-summary", "s", "assistant", "[]", fixtureModel, "", fixtureBase+2)

		if _, err := db.ExecContext(
			context.Background(),
			"UPDATE messages SET is_summary_message = 1 WHERE id = 'm-summary'",
		); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	if !db.Schema().MessagesIsSummaryMessage {
		t.Fatal("Schema.MessagesIsSummaryMessage = false, want true on the current schema")
	}

	byID := map[string]Message{}

	messages, err := db.Messages(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}

	for _, message := range messages {
		byID[message.ID] = message
	}

	if byID["m-plain"].IsSummaryMessage {
		t.Fatal("m-plain IsSummaryMessage = true, want false")
	}

	if !byID["m-summary"].IsSummaryMessage {
		t.Fatal("m-summary IsSummaryMessage = false, want true")
	}

	summaryYields := 0

	for message, err := range db.IterMessages(context.Background(), "s") {
		if err != nil {
			t.Fatalf("IterMessages: %v", err)
		}

		want := message.ID == "m-summary"
		if message.IsSummaryMessage != want {
			t.Fatalf(
				"%s IsSummaryMessage = %v, want %v",
				message.ID,
				message.IsSummaryMessage,
				want,
			)
		}

		if want {
			summaryYields++
		}
	}

	if summaryYields != 1 {
		t.Fatalf("summary yields = %d, want 1", summaryYields)
	}

	legacy := openFixture(t, schemaLegacy)

	legacyMessages, err := legacy.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Messages (legacy): %v", err)
	}

	for _, message := range legacyMessages {
		if message.IsSummaryMessage {
			t.Fatalf("%s IsSummaryMessage = true on a schema without the column", message.ID)
		}
	}
}

// TestMessagePrismFields pins the prism read across both read shapes
// (Messages and IterMessages share scanMessage): values set on a Prism
// turn, NULL zero values on a plain turn, and the legacy-schema zero
// substitution.
func TestMessagePrismFields(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s", "", "Session", 2, fixtureBase, fixtureBase+10)
		insertMessage(t, db, "m-plain", "s", "user", "[]", "", "", fixtureBase+1)
		insertMessage(t, db, "m-prism", "s", "assistant", "[]", fixtureModel, "", fixtureBase+2)

		if _, err := db.ExecContext(
			context.Background(),
			"UPDATE messages SET prism_model_id = 'pm_123', prism_model_name = 'prism-claude', "+
				"prism_hypercredit_savings = 1.5, prism_dollar_savings = 0.25 WHERE id = 'm-prism'",
		); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	if !db.Schema().MessagesPrismModelID || !db.Schema().MessagesPrismModelName ||
		!db.Schema().MessagesPrismHypercreditSavings || !db.Schema().MessagesPrismDollarSavings {
		t.Fatal("Schema prism capabilities = false, want true on the current schema")
	}

	byID := map[string]Message{}

	messages, err := db.Messages(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}

	for _, message := range messages {
		byID[message.ID] = message
	}

	plain := byID["m-plain"]
	if plain.PrismModelID != "" || plain.PrismModelName != "" ||
		plain.PrismHypercreditSavings != 0 || plain.PrismDollarSavings != 0 {
		t.Fatalf("m-plain prism fields = %+v, want zero values (NULL columns)", plain)
	}

	prism := byID["m-prism"]
	if prism.PrismModelID != "pm_123" || prism.PrismModelName != "prism-claude" ||
		prism.PrismHypercreditSavings != 1.5 || prism.PrismDollarSavings != 0.25 {
		t.Fatalf("m-prism prism fields = %+v, want the seeded values", prism)
	}

	for message, err := range db.IterMessages(context.Background(), "s") {
		if err != nil {
			t.Fatalf("IterMessages: %v", err)
		}

		wantSavings := 0.0
		if message.ID == "m-prism" {
			wantSavings = 0.25
		}

		if message.PrismDollarSavings != wantSavings {
			t.Fatalf(
				"%s PrismDollarSavings = %v, want %v (iter path)",
				message.ID,
				message.PrismDollarSavings,
				wantSavings,
			)
		}
	}

	legacy := openFixture(t, schemaLegacy)

	legacyMessages, err := legacy.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Messages (legacy): %v", err)
	}

	for _, message := range legacyMessages {
		if message.PrismModelID != "" || message.PrismDollarSavings != 0 {
			t.Fatalf("%s prism fields non-zero on a schema without the columns", message.ID)
		}
	}
}

// TestMessageModelName pins the v0.101.0 display-name column across both
// read shapes: the stored value, NULL as "", and the legacy-schema
// substitution.
func TestMessageModelName(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s", "", "Session", 2, fixtureBase, fixtureBase+10)
		insertMessage(t, db, "m-plain", "s", "user", "[]", "", "", fixtureBase+1)
		insertMessage(t, db, "m-named", "s", "assistant", "[]", fixtureModel, "", fixtureBase+2)

		if _, err := db.ExecContext(
			context.Background(),
			"UPDATE messages SET model_name = 'MiniMax M3' WHERE id = 'm-named'",
		); err != nil {
			t.Fatal(err)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	if !db.Schema().MessagesModelName {
		t.Fatal("Schema.MessagesModelName = false, want true on the current schema")
	}

	byID := map[string]Message{}

	messages, err := db.Messages(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}

	for _, message := range messages {
		byID[message.ID] = message
	}

	if byID["m-plain"].ModelName != "" {
		t.Fatalf("m-plain ModelName = %q, want empty (NULL column)", byID["m-plain"].ModelName)
	}

	if byID["m-named"].ModelName != "MiniMax M3" {
		t.Fatalf("m-named ModelName = %q, want the seeded value", byID["m-named"].ModelName)
	}

	for message, err := range db.IterMessages(context.Background(), "s") {
		if err != nil {
			t.Fatalf("IterMessages: %v", err)
		}

		want := ""
		if message.ID == "m-named" {
			want = "MiniMax M3"
		}

		if message.ModelName != want {
			t.Fatalf("%s ModelName = %q, want %q (iter path)", message.ID, message.ModelName, want)
		}
	}

	legacy := openFixture(t, schemaLegacy)

	legacyMessages, err := legacy.Messages(context.Background(), "fixture-root")
	if err != nil {
		t.Fatalf("Messages (legacy): %v", err)
	}

	for _, message := range legacyMessages {
		if message.ModelName != "" {
			t.Fatalf("%s ModelName non-empty on a schema without the column", message.ID)
		}
	}
}
