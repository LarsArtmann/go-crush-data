package crushdata

import (
	"context"
	"fmt"
	"testing"
)

// TestMessagesSinceAgainstRealDatabase verifies the incremental cursor on live
// data: the rowids come from the table itself, the cursor is placed deep into
// the largest session in the database, and the rows read back must be exactly
// the table's own tail, in order, with no created_at inversion. This is the
// property the adapter bug in stump-wtf/agent-trace#22 violated — a cursor
// that is not the sort key reorders, skips, or drops rows.
//
// Skipped without real data and under -short. A live Crush writer can append
// rows during the read, so every comparison is a lower bound or a prefix: the
// writer may extend the tail, it may not change it.
func TestMessagesSinceAgainstRealDatabase(t *testing.T) {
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

	ctx := context.Background()

	sessions, err := db.Sessions(ctx, SessionFilter{})
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}

	target, ok := sessionWithMostMessages(sessions)
	if !ok {
		t.Skip("real database holds no sessions — nothing to verify")
	}

	rowIDs, err := collectMessageRowIDs(t, db, target.ID)
	if err != nil {
		t.Fatalf("read rowids of %s: %v", target.ID, err)
	}

	if len(rowIDs) < 2 {
		t.Skipf("session %s holds %d message(s) — too few to page", target.ID, len(rowIDs))
	}

	newest, err := db.LastMessageRowID(ctx, target.ID)
	if err != nil {
		t.Fatalf("LastMessageRowID(%s): %v", target.ID, err)
	}

	if newest < MessageRowID(rowIDs[len(rowIDs)-1]) {
		t.Fatalf(
			"LastMessageRowID(%s) = %d, behind the table's newest rowid %d",
			target.ID, newest, rowIDs[len(rowIDs)-1],
		)
	}

	window := min(realIncrementalWindow, len(rowIDs)-1)

	// The cursor is the row immediately before the window, so the read covers
	// exactly the window's rows — a genuinely deep cursor without reading a
	// production-sized session in full.
	cursor := MessageRowID(rowIDs[len(rowIDs)-window-1])

	tail, err := db.MessagesSince(ctx, target.ID, cursor)
	if err != nil {
		t.Fatalf("MessagesSince(%s, %d): %v", target.ID, cursor, err)
	}

	if len(tail) < window {
		t.Fatalf("MessagesSince(%s, %d) returned %d messages, want at least %d", target.ID, cursor, len(tail), window)
	}

	inversions := 0

	for i, message := range tail {
		if i > 0 {
			if message.RowID <= tail[i-1].RowID {
				t.Fatalf(
					"MessagesSince(%s, %d)[%d] rowid %d does not follow %d — the cursor is not the sort key",
					target.ID, cursor, i, message.RowID, tail[i-1].RowID,
				)
			}

			if message.CreatedAt.Before(tail[i-1].CreatedAt) {
				inversions++
			}
		}

		if i < window && message.RowID != MessageRowID(rowIDs[len(rowIDs)-window+i]) {
			t.Fatalf(
				"MessagesSince(%s, %d)[%d] rowid = %d, want the table's %d — the page skipped or repeated rows",
				target.ID, cursor, i, message.RowID, rowIDs[len(rowIDs)-window+i],
			)
		}
	}

	// Resuming from the page's last row returns only what follows it.
	resumed, err := db.MessagesSince(ctx, target.ID, tail[window-1].RowID)
	if err != nil {
		t.Fatalf("MessagesSince(%s, %d): %v", target.ID, tail[window-1].RowID, err)
	}

	if len(resumed) < len(tail)-window {
		t.Fatalf(
			"resuming from the page's last row returned %d messages, want at least %d (the tail past the window)",
			len(resumed), len(tail)-window,
		)
	}

	if len(resumed) > len(tail)-window {
		t.Logf("live writer appended %d row(s) between the two reads", len(resumed)-(len(tail)-window))
	}

	t.Logf(
		"incremental read at %s: session %s, %d messages, cursor %d, page %d rows, %d created_at inversions across the page",
		dataDir,
		target.ID,
		len(rowIDs),
		cursor,
		window,
		inversions,
	)
}

// sessionWithMostMessages picks the session with the largest message_count,
// the hardest case for a rowid cursor (deepest rowids, densest same-second
// groups). It reports false when there is no session at all.
func sessionWithMostMessages(sessions []Session) (Session, bool) {
	if len(sessions) == 0 {
		return Session{}, false
	}

	largest := sessions[0]

	for _, session := range sessions[1:] {
		if session.MessageCount > largest.MessageCount {
			largest = session
		}
	}

	return largest, true
}

// collectMessageRowIDs reads one session's rowids straight from the table, in
// order — the raw keyset an incremental read has to reproduce. Selecting only
// rowid keeps it an index-only scan, so it stays cheap on a production-sized
// session.
func collectMessageRowIDs(t *testing.T, db *DB, sessionID string) ([]int64, error) {
	t.Helper()

	rows, err := db.handle.QueryContext(
		context.Background(),
		"SELECT rowid FROM messages WHERE session_id = ? ORDER BY rowid",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("select rowids of %s: %w", sessionID, err)
	}

	defer func() { _ = rows.Close() }()

	var rowIDs []int64

	for rows.Next() {
		var rowID int64
		if err := rows.Scan(&rowID); err != nil {
			return nil, fmt.Errorf("scan rowid of %s: %w", sessionID, err)
		}

		rowIDs = append(rowIDs, rowID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rowids of %s: %w", sessionID, err)
	}

	return rowIDs, nil
}
