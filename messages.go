package crushdata

import (
	"context"
	"database/sql"
	"fmt"
	"iter"
)

// Messages returns one session's messages in insertion order (rowid —
// the order Crush wrote the rows), with their parts decoded into typed
// [Part] values.
//
// Insertion order is also the correct tiebreak for the second-precision
// created_at timestamps: Crush generates message IDs with uuid.New()
// (UUIDv4, random), so ordering by (created_at, id) would be deterministic
// but arbitrary within a second — a same-second tool_result could sort
// before its tool_call. rowid is the insertion counter, unique, and
// inversion-free against created_at on real databases.
//
// Parts decoding is tolerant: a single malformed part degrades to
// [UnknownPart] carrying its discriminator and raw payload, so the
// well-formed siblings survive, and a message whose parts JSON is empty or
// wholly unparseable gets nil Parts — either way one corrupted row never
// hides the rest of the session. Callers needing strict all-or-nothing
// validation can use [DecodeParts] on the raw column via their own query.
//
// Summary messages (is_summary_message = 1, written when Crush compacts a
// session's context into a replacement summary) are returned like any other
// row: they carry real content and model attribution, and filtering them
// would break number parity with the collector SQL this library ports
// verbatim. Their [Message.IsSummaryMessage] flag (and the session's
// [Session.SummaryMessageID] pointer) lets consumers skip or specially
// renders them. Pinned by TestSummaryMessagesAreCounted.
//
// Every row carries its [Message.RowID], so a consumer can persist where it
// stopped and continue with [DB.MessagesSince] instead of re-reading the
// session.
func (db *DB) Messages(ctx context.Context, sessionID string) ([]Message, error) {
	return db.readMessages(ctx, sessionID, db.buildMessagesQuery())
}

// IterMessages returns the same messages as [DB.Messages], in the same
// order, as an iterator for sessions too large to materialize as one
// slice:
//
//	for message, err := range db.IterMessages(ctx, sessionID) {
//		if err != nil {
//			break // handle err; iteration stops here
//		}
//		// ...
//	}
//
// Because an iterator cannot return an error up front, failures — a failed
// query, a canceled context, a scan error, or an iteration error — are
// yielded as (Message{}, err) and iteration stops. Breaking out of the
// loop stops the iteration and releases the underlying rows. Each range
// over the returned sequence runs the query anew, so storing it and
// ranging twice reads the session twice.
func (db *DB) IterMessages(ctx context.Context, sessionID string) iter.Seq2[Message, error] {
	return db.streamMessages(ctx, sessionID, db.buildMessagesQuery())
}

// readMessages runs one messages query and lifts every row into a Message;
// sessionID attributes the rows, names them in the error, and binds to the
// query's leading `session_id = ?`, so the row set and the attribution can
// never disagree. extraArgs are the page's remaining bind values.
func (db *DB) readMessages(
	ctx context.Context,
	sessionID, query string,
	extraArgs ...any,
) ([]Message, error) {
	rows, err := db.handle.QueryContext(ctx, query, append([]any{sessionID}, extraArgs...)...)
	if err != nil {
		return nil, fmt.Errorf("read messages of session %s from %s: %w", sessionID, db.path, err)
	}

	return collectRows(rows, "message", func(rows *sql.Rows) (Message, error) {
		return scanMessage(rows, sessionID)
	})
}

// streamMessages is [DB.readMessages] as an iterator: the shared body of
// [DB.IterMessages] and [DB.IterMessagesSince].
func (db *DB) streamMessages(
	ctx context.Context,
	sessionID, query string,
	extraArgs ...any,
) iter.Seq2[Message, error] {
	return func(yield func(Message, error) bool) {
		rows, err := db.handle.QueryContext(ctx, query, append([]any{sessionID}, extraArgs...)...)
		if err != nil {
			//nolint:exhaustruct // error yield: the message is intentionally zero
			yield(Message{}, fmt.Errorf("read messages of session %s from %s: %w", sessionID, db.path, err))

			return
		}

		defer func() { _ = rows.Close() }()

		for rows.Next() {
			message, err := scanMessage(rows, sessionID)
			if err != nil {
				//nolint:exhaustruct // error yield: the message is intentionally zero
				yield(Message{}, err)

				return
			}

			if !yield(message, nil) {
				return
			}
		}

		if err := rows.Err(); err != nil {
			//nolint:exhaustruct // error yield: the message is intentionally zero
			yield(Message{}, fmt.Errorf("iterate message rows: %w", err))
		}
	}
}

// scanMessage lifts one row into a Message, decoding its parts tolerantly —
// the shared row logic of every message read.
func scanMessage(rows *sql.Rows, sessionID string) (Message, error) {
	var (
		rowID                   int64
		message                 Message
		parts                   string
		model                   sql.NullString
		provider                sql.NullString
		modelName               sql.NullString
		prismModelID            sql.NullString
		prismModelName          sql.NullString
		prismHypercreditSavings sql.NullFloat64
		prismDollarSavings      sql.NullFloat64
		createdAtUnix           int64
		updatedAtUnix           int64
		finishedAt              sql.NullInt64
		isSummary               sql.NullInt64
	)

	err := rows.Scan(
		&rowID,
		&message.ID,
		&message.Role,
		&parts,
		&model,
		&provider,
		&createdAtUnix,
		&updatedAtUnix,
		&finishedAt,
		&isSummary,
		&prismModelID,
		&prismModelName,
		&prismHypercreditSavings,
		&prismDollarSavings,
		&modelName,
	)
	if err != nil {
		return Message{}, fmt.Errorf("scan message row: %w", err)
	}

	message.RowID = MessageRowID(rowID)
	message.SessionID = sessionID
	message.Model = model.String
	message.Provider = provider.String
	message.ModelName = modelName.String
	message.CreatedAt = unixTime(createdAtUnix)
	message.UpdatedAt = unixTime(updatedAtUnix)
	message.FinishedAt = unixTime(finishedAt.Int64)
	message.IsSummaryMessage = isSummary.Int64 != 0
	message.PrismModelID = prismModelID.String
	message.PrismModelName = prismModelName.String
	message.PrismHypercreditSavings = prismHypercreditSavings.Float64
	message.PrismDollarSavings = prismDollarSavings.Float64

	decoded, err := decodeParts(parts, false)
	if err != nil {
		decoded = nil
	}

	message.Parts = decoded

	return message, nil
}

// buildMessagesQuery constructs the messages SELECT, substituting NULL for
// columns the database predates. `session_id = ?` must stay its first
// placeholder — readMessages and streamMessages bind the session ID to it.
func (db *DB) buildMessagesQuery() string {
	return "SELECT " + db.messageColumns() + " FROM messages WHERE session_id = ? ORDER BY rowid"
}

// messageColumns is the SELECT list shared by every message read. rowid leads
// it: it is both the insertion order and the incremental cursor, so every read
// hands back the position it can be resumed from. Probe-gated columns
// substitute a literal default instead.
func (db *DB) messageColumns() string {
	modelExpr := "NULL AS model"
	if db.schema.MessagesModel {
		modelExpr = "model"
	}

	providerExpr := "NULL AS provider"
	if db.schema.MessagesProvider {
		providerExpr = "provider"
	}

	finishedExpr := "NULL AS finished_at"
	if db.schema.MessagesFinishedAt {
		finishedExpr = "finished_at"
	}

	isSummaryExpr := "0 AS is_summary_message"
	if db.schema.MessagesIsSummaryMessage {
		isSummaryExpr = "is_summary_message"
	}

	prismModelIDExpr := "NULL AS prism_model_id"
	if db.schema.MessagesPrismModelID {
		prismModelIDExpr = "prism_model_id"
	}

	prismModelNameExpr := "NULL AS prism_model_name"
	if db.schema.MessagesPrismModelName {
		prismModelNameExpr = "prism_model_name"
	}

	prismHyperExpr := "NULL AS prism_hypercredit_savings"
	if db.schema.MessagesPrismHypercreditSavings {
		prismHyperExpr = "prism_hypercredit_savings"
	}

	prismDollarExpr := "NULL AS prism_dollar_savings"
	if db.schema.MessagesPrismDollarSavings {
		prismDollarExpr = "prism_dollar_savings"
	}

	modelNameExpr := "NULL AS model_name"
	if db.schema.MessagesModelName {
		modelNameExpr = modelNameColumn
	}

	return fmt.Sprintf(
		"rowid, id, role, parts, %s, %s, created_at, updated_at, %s, %s, %s, %s, %s, %s, %s",
		modelExpr,
		providerExpr,
		finishedExpr,
		isSummaryExpr,
		prismModelIDExpr,
		prismModelNameExpr,
		prismHyperExpr,
		prismDollarExpr,
		modelNameExpr,
	)
}
