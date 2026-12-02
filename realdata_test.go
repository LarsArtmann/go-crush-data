package crushdata

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// realDataDir resolves the real database directory for the env-gated tests:
// CRUSH_DATA_REAL_DATA_DIR when set, else ../.crush when it holds a database.
// The bool reports whether real data is available at all.
func realDataDir(t *testing.T) (string, bool) {
	t.Helper()

	if dataDir := os.Getenv("CRUSH_DATA_REAL_DATA_DIR"); dataDir != "" {
		return dataDir, true
	}

	candidate, err := filepath.Abs(filepath.Join("..", ".crush"))
	if err != nil {
		return "", false
	}

	if _, statErr := os.Stat(filepath.Join(candidate, DBName)); statErr != nil {
		return "", false
	}

	return candidate, true
}

// partCensus is the result of scanning raw parts entries on disk: how often
// each discriminator appears, how many entries were seen, how many rows could
// not be parsed as arrays at all, and whether the byte budget stopped the
// scan before the window ended.
type partCensus struct {
	kinds       map[string]int
	entries     int
	unparseable int
	bytes       int64
	truncated   bool
}

// knownPartKinds is the complete discriminator set Crush v0.104.0 writes
// (the decode table in parts.go plus the two attachment pass-throughs).
// Anything else in a real database means upstream added a part type.
var knownPartKinds = map[string]bool{
	partText:           true,
	partReasoning:      true,
	partToolCall:       true,
	partToolResult:     true,
	partFinish:         true,
	partShellCommand:   true,
	partSubAgentReport: true,
	partImageURL:       true,
	partBinary:         true,
}

// unknownKinds returns the discriminators this library does not know,
// sorted. Typeless entries (empty type, null data — Crush has always written
// them and the decoder skips them by design) are not drift and stay excluded.
func (c partCensus) unknownKinds() []string {
	unknown := make([]string, 0, len(c.kinds))
	for kind := range c.kinds {
		if kind != "" && !knownPartKinds[kind] {
			unknown = append(unknown, kind)
		}
	}

	sort.Strings(unknown)

	return unknown
}

// The census walks the most recent partCensusWindow messages per database
// (every message when CRUSH_DATA_CENSUS_FULL=1) and stops early once
// partCensusByteBudget of raw parts JSON has been read, newest rows first.
// Two ceilings because rows vary by four orders of magnitude: the row window
// bounds the rowid-index walk, while the byte budget bounds payload I/O —
// registry databases carry recent messages of up to multiple megabytes each
// (measured 2026-09-08: a 2000-row tail of one project database held
// 100–200 MB of parts), so rows alone cannot cap the cost.
const (
	partCensusWindow     = 50_000
	partCensusByteBudget = 256 << 20
)

// censusPartDiscriminators aggregates the raw `{type,data}` discriminators of
// a database's most recent parts entries, parsing in Go rather than through
// SQLite's json_each (whose per-element rendering in the transpiled driver is
// the slow path) and decoding payloads as json.RawMessage, so cost tracks
// bytes read, not payload depth. Rows that are not valid JSON are counted,
// not failed — corruption is a different problem than drift, and
// DB.Messages already degrades such rows to nil Parts. messages.rowid is
// insertion order, so the rowid bound and the DESC scan select the newest
// rows without walking the rest of the table.
func censusPartDiscriminators(ctx context.Context, handle *sql.DB) (partCensus, error) {
	census := partCensus{kinds: make(map[string]int)}

	var maxRowID int64
	if err := handle.QueryRowContext(ctx, "SELECT COALESCE(MAX(rowid), 0) FROM messages").
		Scan(&maxRowID); err != nil {
		return partCensus{}, fmt.Errorf("find newest message row: %w", err)
	}

	// rowids start at 1, so a lower bound of 0 selects every row in full mode.
	lowerBound := int64(0)
	full := os.Getenv("CRUSH_DATA_CENSUS_FULL") == "1"

	if !full {
		lowerBound = maxRowID - partCensusWindow
	}

	rows, err := handle.QueryContext(ctx, `
		SELECT parts FROM messages
		WHERE rowid > ? AND parts IS NOT NULL AND parts != '[]'
		ORDER BY rowid DESC`, lowerBound)
	if err != nil {
		return partCensus{}, fmt.Errorf("census part kinds: %w", err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return partCensus{}, fmt.Errorf("scan parts row: %w", err)
		}

		census.bytes += int64(len(raw))

		var entries []rawPart
		if err := json.Unmarshal(raw, &entries); err != nil {
			census.unparseable++
		} else {
			for _, entry := range entries {
				census.kinds[entry.Type]++
				census.entries++
			}
		}

		if !full && census.bytes >= partCensusByteBudget {
			census.truncated = true

			break
		}
	}

	if err := rows.Err(); err != nil {
		return partCensus{}, fmt.Errorf("census part kinds: %w", err)
	}

	return census, nil
}

// sortedHistogram renders a histogram deterministically for logs.
func sortedHistogram(counts map[string]int) string {
	kinds := make([]string, 0, len(counts))
	for kind := range counts {
		kinds = append(kinds, kind)
	}

	sort.Strings(kinds)

	rendered := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		rendered = append(rendered, fmt.Sprintf("%s=%d", kind, counts[kind]))
	}

	return "{" + strings.Join(rendered, " ") + "}"
}

// sweepTotals accumulates what one real-data sweep saw, for the final log.
type sweepTotals struct {
	messages      int
	parts         int
	graphNodes    int
	readFilePaths int
	todoLists     int
	partKinds     map[string]int
}

// sweepRealSession exercises every per-session read API against one real
// session and cross-checks the two message shapes against each other.
func sweepRealSession(t *testing.T, db *DB, session Session, totals *sweepTotals) {
	t.Helper()

	ctx := context.Background()

	if _, err := db.Session(ctx, session.ID); err != nil {
		t.Fatalf("Session(%s): %v", session.ID, err)
	}

	rows, sliceParts := messagesAgreeAcrossShapes(t, db, session)

	for _, message := range rows {
		for _, part := range message.Parts {
			totals.partKinds[decodedPartKind(part)]++
		}
	}

	sweepIncremental(t, db, session, rows)

	graph, err := db.AgentGraph(ctx, session.ID)
	if err != nil {
		t.Fatalf("AgentGraph(%s): %v", session.ID, err)
	}

	paths, err := db.ReadFiles(ctx, session.ID)
	if err != nil {
		t.Fatalf("ReadFiles(%s): %v", session.ID, err)
	}

	if session.Todos != nil {
		if _, err := DecodeTodos(session.Todos); err != nil {
			t.Fatalf("DecodeTodos(%s): %v", session.ID, err)
		}
	}

	totals.messages += len(rows)
	totals.parts += sliceParts
	totals.graphNodes += len(graph.Nodes)
	totals.readFilePaths += len(paths)

	if session.Todos != nil {
		totals.todoLists++
	}
}

// sweepIncremental checks the incremental path against the full read that
// just ran: resuming from a row returns that row's successors, in insertion
// order, through both the slice and the iterator API. A live Crush writer can
// append rows between the two reads, so the comparison is a prefix check with
// lower bounds — never equality.
// messagesAgreeAcrossShapes reads one session through both Messages and
// IterMessages and requires identical counts. A real data dir is often the
// live one Crush is writing to (the session running this test), so the two
// reads can land either side of an appended part; the pair is re-read a few
// times and only a persistent disagreement fails.
func messagesAgreeAcrossShapes(t *testing.T, db *DB, session Session) ([]Message, int) {
	t.Helper()

	ctx := context.Background()

	const attempts = 3

	var last streamedShape

	var lastRows []Message

	lastParts := 0

	for range attempts {
		rows, sliceParts, streamed := readBothShapes(t, db, ctx, session)
		if streamed.messages == len(rows) && streamed.parts == sliceParts {
			return rows, sliceParts
		}

		lastRows, lastParts, last = rows, sliceParts, streamed
	}

	t.Fatalf(
		"IterMessages(%s) streamed %d messages / %d parts, Messages returned %d / %d"+
			" — the two shapes disagree on %d consecutive reads",
		session.ID, last.messages, last.parts, len(lastRows), lastParts, attempts,
	)

	return nil, 0
}

type streamedShape struct {
	messages int
	parts    int
}

func readBothShapes(t *testing.T, db *DB, ctx context.Context, session Session) ([]Message, int, streamedShape) {
	t.Helper()

	rows, err := db.Messages(ctx, session.ID)
	if err != nil {
		t.Fatalf("Messages(%s): %v", session.ID, err)
	}

	sliceParts := 0

	for _, message := range rows {
		sliceParts += len(message.Parts)
	}

	streamed := streamedShape{}

	for message, err := range db.IterMessages(ctx, session.ID) {
		if err != nil {
			t.Fatalf("IterMessages(%s): %v", session.ID, err)
		}

		streamed.messages++
		streamed.parts += len(message.Parts)
	}

	return rows, sliceParts, streamed
}

func sweepIncremental(t *testing.T, db *DB, session Session, rows []Message) {
	t.Helper()

	ctx := context.Background()

	if len(rows) == 0 {
		cursor, err := db.LastMessageRowID(ctx, session.ID)
		if err != nil {
			t.Fatalf("LastMessageRowID(%s): %v", session.ID, err)
		}

		if cursor != 0 {
			t.Fatalf("LastMessageRowID(%s) = %d, want 0 for a session with no messages", session.ID, cursor)
		}

		return
	}

	newest := rows[len(rows)-1].RowID

	cursor, err := db.LastMessageRowID(ctx, session.ID)
	if err != nil {
		t.Fatalf("LastMessageRowID(%s): %v", session.ID, err)
	}

	if cursor < newest {
		t.Fatalf("LastMessageRowID(%s) = %d, behind the newest row just read (%d)", session.ID, cursor, newest)
	}

	resume := rows[0].RowID

	rest, err := db.MessagesSince(ctx, session.ID, resume)
	if err != nil {
		t.Fatalf("MessagesSince(%s, %d): %v", session.ID, resume, err)
	}

	if len(rest) < len(rows)-1 {
		t.Fatalf(
			"MessagesSince(%s, %d) returned %d messages, want at least %d",
			session.ID, resume, len(rest), len(rows)-1,
		)
	}

	for i, message := range rest {
		if i >= len(rows)-1 {
			break // appended by a live writer after the full read
		}

		if message.RowID != rows[i+1].RowID || message.ID != rows[i+1].ID {
			t.Fatalf(
				"MessagesSince(%s, %d)[%d] = %s@%d, want %s@%d — incremental and full reads disagree",
				session.ID, resume, i, message.ID, message.RowID, rows[i+1].ID, rows[i+1].RowID,
			)
		}
	}

	streamed := 0

	for _, err := range db.IterMessagesSince(ctx, session.ID, resume) {
		if err != nil {
			t.Fatalf("IterMessagesSince(%s, %d): %v", session.ID, resume, err)
		}

		streamed++
	}

	if streamed < len(rows)-1 {
		t.Fatalf(
			"IterMessagesSince(%s, %d) yielded %d messages, want at least %d",
			session.ID, resume, streamed, len(rows)-1,
		)
	}
}
