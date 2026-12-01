package crushdata

import (
	"context"
	"fmt"
	"iter"
)

// MessagesSince returns the session's messages inserted after afterRowID, in
// insertion order — the keyset page an incremental consumer reads once it has
// handled everything up to a cursor. afterRowID 0 returns the whole session,
// row for row what [DB.Messages] returns; the RowID of the last message a
// consumer handled returns exactly what Crush appended since.
//
// The cursor is a rowid and not a timestamp, deliberately. A
// `created_at > watermark` filter loses data permanently: created_at holds
// whole seconds, so every message written in the cursor's own second — the
// common case in a live session, where a poll resumes mid-second — is
// excluded, and because the cursor only moves forward those rows are never
// read again. A rowid is unique and monotonic, so a strict `rowid > cursor`
// can neither skip a row nor repeat one, and it is the same column the
// ordering uses, so the page boundary and the order cannot disagree.
// [MessageRowID] spells the distinction out in the type system.
//
// Cursors are per session: a rowid is unique per database, but the cursor
// only means anything next to the session it was read from. Consumers that
// withhold rows — holding back a tool call whose result has not arrived, for
// instance — resume from the rowid of the last message they released rather
// than the last one they read; the withheld rows come back on the next read,
// which is what makes the withholding safe instead of lossy.
//
// Parts decoding, summary-message handling, and tolerance toward malformed
// rows are exactly as documented on [DB.Messages].
func (db *DB) MessagesSince(ctx context.Context, sessionID string, afterRowID MessageRowID) ([]Message, error) {
	return db.readMessages(ctx, sessionID, db.buildMessagesSinceQuery(), afterRowID)
}

// IterMessagesSince returns the same rows as [DB.MessagesSince], in the same
// order, as an iterator for pages too large to materialize as one slice:
//
//	for message, err := range db.IterMessagesSince(ctx, sessionID, cursor) {
//		if err != nil {
//			break // handle err; iteration stops here
//		}
//		// ...
//	}
//
// Its failure and early-break behavior is [DB.IterMessages]'s: failures are
// yielded as (Message{}, err) and stop the iteration, breaking out releases
// the rows, and each range runs the query anew.
func (db *DB) IterMessagesSince(
	ctx context.Context,
	sessionID string,
	afterRowID MessageRowID,
) iter.Seq2[Message, error] {
	return db.streamMessages(ctx, sessionID, db.buildMessagesSinceQuery(), afterRowID)
}

// LastMessageRowID returns the rowid of the session's newest message — the
// cursor that means "everything written so far is accounted for", for a
// consumer that starts tailing a session whose history it does not want to
// replay. Pair it with [DB.MessagesSince]; 0 means the session has no
// messages yet, and reads as "no history" there too.
//
// It is a rowid, so it is exact where a timestamp watermark is not: the value
// moves only when Crush appends a row, and no two rows share it. The newest
// row may still be one Crush is streaming, though — the cursor is where the
// writer is, not a promise that the turn is complete. A consumer that must
// not act on a partial turn holds its own cursor at the last row it considers
// complete; rowids already written never move, so the difference is a re-read,
// not a gap.
//
// A session ID that does not exist reads 0 rather than failing, matching
// [DB.Messages], which returns an empty slice for it. The read is a covering
// index seek on messages(session_id) — confirmed with EXPLAIN QUERY PLAN on a
// real database — so holding one cursor per session costs an index lookup,
// not a scan of the session's rows.
func (db *DB) LastMessageRowID(ctx context.Context, sessionID string) (MessageRowID, error) {
	var rowID int64

	err := db.handle.QueryRowContext(ctx, lastMessageRowIDQuery, sessionID).Scan(&rowID)
	if err != nil {
		return 0, fmt.Errorf("read the newest message rowid of session %s from %s: %w", sessionID, db.path, err)
	}

	return MessageRowID(rowID), nil
}

// buildMessagesSinceQuery is [DB.buildMessagesQuery] as a keyset page: the
// same columns, restricted to rows past the cursor. The WHERE and the ORDER BY
// name the same column on purpose — a page boundary drawn on one column while
// the order comes from another is how rows get skipped or repeated.
func (db *DB) buildMessagesSinceQuery() string {
	return "SELECT " + db.messageColumns() +
		" FROM messages WHERE session_id = ? AND rowid > ? ORDER BY rowid"
}

// lastMessageRowIDQuery seeks the session's highest rowid. MAX over the
// session_id index is a covering-index lookup (verified with EXPLAIN QUERY
// PLAN), so a per-session cursor costs an index probe rather than a walk; the
// COALESCE keeps a session with no messages at 0 instead of NULL.
const lastMessageRowIDQuery = "SELECT COALESCE(MAX(rowid), 0) FROM messages WHERE session_id = ?"
