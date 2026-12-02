package crushdata

import (
	"context"
	"testing"
)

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
