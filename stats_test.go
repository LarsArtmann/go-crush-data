package crushdata

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestStatsDay(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	stats, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay()})
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}

	if stats.SessionCount != 2 {
		t.Fatalf("SessionCount = %d, want 2", stats.SessionCount)
	}

	if stats.MessageCount != 11 {
		t.Fatalf("MessageCount = %d, want 11 (sum of session message_count)", stats.MessageCount)
	}

	if stats.PromptTokens != 5000 || stats.CompletionTokens != 1500 {
		t.Fatalf("tokens = %d/%d, want 5000/1500", stats.PromptTokens, stats.CompletionTokens)
	}

	if stats.CostUSD != 0.0234 {
		t.Fatalf("CostUSD = %v, want 0.0234", stats.CostUSD)
	}

	if len(stats.Models) != 1 || stats.Models[0] != "minimax/minimax-m3" {
		t.Fatalf("Models = %v", stats.Models)
	}

	if len(stats.Providers) != 0 {
		t.Fatalf("Providers = %v, want none in fixture", stats.Providers)
	}

	if len(stats.SessionTitles) != 2 {
		t.Fatalf("SessionTitles = %v", stats.SessionTitles)
	}

	// fixtureBase is 2026-08-04T12:00 UTC → hour 12.
	if stats.HourHistogram[12] != 2 {
		t.Fatalf("HourHistogram[12] = %d, want 2", stats.HourHistogram[12])
	}
}

func TestStatsOtherDayIsEmpty(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	stats, err := db.Stats(context.Background(), StatsFilter{Day: fixtureDay().AddDate(0, 0, 3)})
	if err != nil {
		t.Fatal(err)
	}

	if stats.SessionCount != 0 || stats.MessageCount != 0 || stats.CostUSD != 0 {
		t.Fatalf("stats = %+v, want zero", stats)
	}

	if len(stats.ModelBreakdown) != 0 {
		t.Fatalf("ModelBreakdown = %+v, want none", stats.ModelBreakdown)
	}
}

func TestStatsAllTime(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	stats, err := db.Stats(context.Background(), StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}

	if stats.SessionCount != 2 {
		t.Fatalf("SessionCount = %d, want 2 (no day filter)", stats.SessionCount)
	}

	if len(stats.ModelBreakdown) != 1 || stats.ModelBreakdown[0].Model != "minimax/minimax-m3" {
		t.Fatalf("ModelBreakdown = %+v, want one model across all time", stats.ModelBreakdown)
	}
}

func TestStatsModelBreakdownDoubleCountTrap(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(db *sql.DB) {
		insertSession(t, db, "s1", "", "One model, many messages", 4, fixtureBase, fixtureBase+9)
		insertMessage(t, db, "m1", "s1", "assistant", `[]`, "model-a", "prov", fixtureBase)
		insertMessage(t, db, "m2", "s1", "assistant", `[]`, "model-a", "prov", fixtureBase+1)
		insertMessage(t, db, "m3", "s1", "assistant", `[]`, "model-a", "prov", fixtureBase+2)
		// A message without a model must not drag the session into the
		// breakdown (its tokens belong to no model attribution).
		insertMessage(t, db, "m4", "s1", "user", `[]`, "", "", fixtureBase+3)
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

	if len(stats.ModelBreakdown) != 1 {
		t.Fatalf("ModelBreakdown = %+v, want exactly one model", stats.ModelBreakdown)
	}

	breakdown := stats.ModelBreakdown[0]
	if breakdown.SessionCount != 1 {
		t.Fatalf("SessionCount = %d, want 1 — sessions must not be counted once per message", breakdown.SessionCount)
	}

	if breakdown.MessageCount != 4 {
		t.Fatalf(
			"MessageCount = %d, want 4 (every message of the attributed session, matching the historical subquery)",
			breakdown.MessageCount,
		)
	}
}
