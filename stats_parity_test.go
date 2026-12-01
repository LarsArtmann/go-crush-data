package crushdata

import (
	"context"
	"testing"
	"time"
)

// assertCrushDailyCollectorParity requires this library's Stats numbers to
// match the exact SQL crush-daily's collector ran before this library
// existed, re-run raw against the same database. The queries are copied
// verbatim (modulo formatting) from crush-daily internal/collector/
// collector.go so a refactor here can never silently change the analytics.
// Shared by the fixture parity test and the real-data cross-check.
func assertCrushDailyCollectorParity(t *testing.T, db *DB, day time.Time) {
	t.Helper()

	stats, err := db.Stats(context.Background(), StatsFilter{Day: day})
	if err != nil {
		t.Fatal(err)
	}

	dayText := day.Format("2006-01-02")

	var (
		sessionCount     int
		messageCount     int
		promptTokens     int64
		completionTokens int64
		costUSD          float64
	)

	err = db.handle.QueryRowContext(context.Background(), `
		SELECT
			COUNT(*),
			COALESCE(SUM(message_count), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(SUM(cost), 0)
		FROM sessions
		WHERE date(created_at, 'unixepoch') = ?
	`, dayText).Scan(&sessionCount, &messageCount, &promptTokens, &completionTokens, &costUSD)
	if err != nil {
		t.Fatal(err)
	}

	if stats.SessionCount != sessionCount || stats.MessageCount != messageCount ||
		stats.PromptTokens != promptTokens || stats.CompletionTokens != completionTokens ||
		stats.CostUSD != costUSD {
		t.Fatalf(
			"session aggregates diverge: got %+v want %d/%d/%d/%d/%v",
			stats, sessionCount, messageCount, promptTokens, completionTokens, costUSD,
		)
	}

	models := collectStrings(t, db, `
		SELECT DISTINCT model FROM messages
		WHERE session_id IN (
			SELECT id FROM sessions WHERE date(created_at, 'unixepoch') = ?
		) AND model IS NOT NULL AND model != ''
	`, dayText)

	if len(models) != len(stats.Models) {
		t.Fatalf("models = %v, stats.Models = %v", models, stats.Models)
	}

	titles := collectStrings(t, db, `
		SELECT title FROM sessions
		WHERE date(created_at, 'unixepoch') = ? AND title IS NOT NULL
		ORDER BY message_count DESC
		LIMIT 20
	`, dayText)

	if len(titles) != len(stats.SessionTitles) {
		t.Fatalf("titles = %v, stats.SessionTitles = %v", titles, stats.SessionTitles)
	}

	breakdownRows, err := db.handle.QueryContext(context.Background(), `
		WITH per_session AS (
			SELECT
				m.model AS model,
				s.id AS session_id,
				s.prompt_tokens AS prompt_tokens,
				s.completion_tokens AS completion_tokens,
				s.cost AS cost,
				(SELECT COUNT(*) FROM messages m2 WHERE m2.session_id = s.id) AS messages
			FROM messages m
			JOIN sessions s ON s.id = m.session_id
			WHERE s.id IN (
				SELECT id FROM sessions WHERE date(created_at, 'unixepoch') = ?
			)
			AND m.model IS NOT NULL AND m.model != ''
			GROUP BY m.model, s.id
		)
		SELECT
			model,
			COUNT(*) AS sessions,
			SUM(messages) AS messages,
			SUM(prompt_tokens) AS prompt_tokens,
			SUM(completion_tokens) AS completion_tokens,
			SUM(cost) AS cost
		FROM per_session
		GROUP BY model
		ORDER BY cost DESC
		LIMIT 20
	`, dayText)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = breakdownRows.Close() }()

	var legacy []ModelStat

	for breakdownRows.Next() {
		var stat ModelStat

		err := breakdownRows.Scan(
			&stat.Model, &stat.SessionCount, &stat.MessageCount,
			&stat.PromptTokens, &stat.CompletionTokens, &stat.CostUSD,
		)
		if err != nil {
			t.Fatal(err)
		}

		legacy = append(legacy, stat)
	}

	if err := breakdownRows.Err(); err != nil {
		t.Fatal(err)
	}

	if len(legacy) != len(stats.ModelBreakdown) {
		t.Fatalf("breakdown rows = %d, stats.ModelBreakdown = %d", len(legacy), len(stats.ModelBreakdown))
	}

	for i := range legacy {
		if legacy[i] != stats.ModelBreakdown[i] {
			t.Fatalf("breakdown[%d] = %+v, stats = %+v", i, legacy[i], stats.ModelBreakdown[i])
		}
	}
}

// TestStatsParityWithCrushDailySQL runs the collector-parity assertion
// against the standard fixture; TestStatsParityWithCrushDailySQLOnRealDatabase
// runs it against live data.
func TestStatsParityWithCrushDailySQL(t *testing.T) {
	t.Parallel()

	db := openFixture(t, schemaCurrent)

	assertCrushDailyCollectorParity(t, db, fixtureDay())
}

// TestStatsParityWithCrushDailySQLOnRealDatabase is the real-data half of the
// consumer contract behind the verbatim-SQL rule: this library's Stats and
// the old collector SQL must produce identical numbers on a live database,
// not just on fixtures. Day-filtered on purpose and pinned to the day of the
// newest session so the comparison is never vacuous (all-time Stats
// DISTINCTs every message row and starves on production-sized databases —
// see TestAllAPIOnRealDatabase). Skipped without real data and under -short.
func TestStatsParityWithCrushDailySQLOnRealDatabase(t *testing.T) {
	if testing.Short() {
		t.Skip("real-data sweep (slow) in -short mode")
	}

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

	sessions, err := db.Sessions(context.Background(), SessionFilter{Limit: 1})
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}

	if len(sessions) == 0 {
		t.Skip("real database holds no sessions — nothing to compare")
	}

	assertCrushDailyCollectorParity(t, db, sessions[0].CreatedAt)
}

func collectStrings(t *testing.T, db *DB, query string, args ...any) []string {
	t.Helper()

	rows, err := db.handle.QueryContext(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	var values []string

	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}

		values = append(values, value)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return values
}
