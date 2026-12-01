package crushdata

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

// TestStatsModelsProvidersOrderedAscending pins that Models and Providers
// are returned in ascending alphabetical order (ORDER BY was added to make
// the DISTINCT output deterministic; previously the order was undefined).
func TestStatsModelsProvidersOrderedAscending(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "multi-model-session", "", "Multi-model", 5, fixtureBase, fixtureBase)

		models := []string{"zeta/large", "alpha/small", "mid/medium", "alpha/small", "zeta/large"}
		providers := []string{"openrouter", "anthropic", "openai", "anthropic", "openrouter"}

		for i, msg := range fixtureMessages[:5] {
			insertMessage(t, db, msg.id, "multi-model-session", msg.role, msg.parts,
				models[i], providers[i], fixtureBase+int64(i))
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	stats, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay()})
	if err != nil {
		t.Fatal(err)
	}

	wantModels := []string{"alpha/small", "mid/medium", "zeta/large"}
	if len(stats.Models) != len(wantModels) {
		t.Fatalf("Models = %v, want %v", stats.Models, wantModels)
	}

	for i, want := range wantModels {
		if stats.Models[i] != want {
			t.Fatalf("Models[%d] = %q, want %q (ascending)", i, stats.Models[i], want)
		}
	}

	wantProviders := []string{"anthropic", "openai", "openrouter"}
	if len(stats.Providers) != len(wantProviders) {
		t.Fatalf("Providers = %v, want %v", stats.Providers, wantProviders)
	}

	for i, want := range wantProviders {
		if stats.Providers[i] != want {
			t.Fatalf("Providers[%d] = %q, want %q (ascending)", i, stats.Providers[i], want)
		}
	}
}

// TestStatsCapsAt20 pins the documented result caps on Stats.SessionTitles
// and Stats.ModelBreakdown: with more than 20 sessions and models, both
// slices truncate at exactly 20 entries — silently, as their field docs
// promise — keeping the top sessions by message count and the top models
// by cost.
func TestStatsCapsAt20(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		for i := range 25 {
			id := fmt.Sprintf("s-%02d", i)
			seedSessionWithEconomics(
				db, id, "", fmt.Sprintf("Session %d", i),
				i+1, 0, 0, float64(i+1), fixtureBase, fixtureBase,
			)
			insertMessage(t, db, "m-"+id, id, "assistant", "[]", fmt.Sprintf("model-%02d", i), "", fixtureBase)
		}
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	stats, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay()})
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}

	if len(stats.SessionTitles) != 20 {
		t.Fatalf("SessionTitles = %d entries, want exactly 20 (documented cap)", len(stats.SessionTitles))
	}

	if stats.SessionTitles[0] != "Session 24" {
		t.Fatalf("SessionTitles[0] = %q, want the most-active session first", stats.SessionTitles[0])
	}

	if len(stats.ModelBreakdown) != 20 {
		t.Fatalf("ModelBreakdown = %d entries, want exactly 20 (documented cap)", len(stats.ModelBreakdown))
	}

	if stats.ModelBreakdown[0].Model != "model-24" {
		t.Fatalf("ModelBreakdown[0].Model = %q, want the highest-cost model first", stats.ModelBreakdown[0].Model)
	}
}

// TestSummaryMessagesAreCounted pins the is_summary_message decision (the
// messages.go/stats.go doc comments restate it): summary rows — upstream
// writes them via message.Create with IsSummaryMessage when compacting a
// session's context — carry real content and model attribution, so they are
// counted everywhere regular messages are. Here the summary row is the ONLY
// attributed message of its session: any filtering would silently empty
// Models and ModelBreakdown. Excluding summaries would also break number
// parity with the crush-daily collector SQL (assertCrushDailyCollectorParity),
// whose queries never filtered the flag either.
func TestSummaryMessagesAreCounted(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(handle *sql.DB) {
		insertSession(t, handle, "s1", "", "Compacted session", 2, fixtureBase, fixtureBase+9)
		insertMessage(t, handle, "m1", "s1", "user", `[{"type":"text","data":{"text":"long prefix"}}]`,
			"", "", fixtureBase)

		_, err := handle.ExecContext(context.Background(), `
			INSERT INTO messages (id, session_id, role, parts, model, provider, created_at, updated_at, is_summary_message)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
		`, "m2", "s1", "assistant", `[{"type":"text","data":{"text":"summary of the prefix"}}]`,
			fixtureModel, "", fixtureBase+1, fixtureBase+1)
		if err != nil {
			t.Fatal(err)
		}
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

	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2 (the summary row is returned like any other)", len(messages))
	}

	if text, ok := messages[1].Parts[0].(TextPart); !ok || text.Text != "summary of the prefix" {
		t.Fatalf("messages[1].Parts[0] = %#v, want the summary TextPart", messages[1].Parts[0])
	}

	stats, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay()})
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}

	if len(stats.Models) != 1 || stats.Models[0] != fixtureModel {
		t.Fatalf("Models = %v, want the summary row's %q counted", stats.Models, fixtureModel)
	}

	if len(stats.ModelBreakdown) != 1 || stats.ModelBreakdown[0].Model != fixtureModel {
		t.Fatalf("ModelBreakdown = %+v, want the summary-attributed session", stats.ModelBreakdown)
	}

	if stats.ModelBreakdown[0].MessageCount != 2 {
		t.Fatalf(
			"MessageCount = %d, want 2 (all messages of the attributed session, matching the historical subquery)",
			stats.ModelBreakdown[0].MessageCount,
		)
	}
}
