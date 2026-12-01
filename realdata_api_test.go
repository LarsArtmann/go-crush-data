package crushdata

import (
	"context"
	"testing"
)

// TestAllAPIOnRealDatabase sweeps every public read API across a real
// database when one is present, proving Messages, IterMessages, the
// incremental reads (MessagesSince, IterMessagesSince, LastMessageRowID),
// Stats, AgentGraph, ReadFiles, and todos decoding against live data instead
// of fixtures — the ad-hoc verification sweep that verification sessions kept
// rebuilding by hand. Skipped when no local database exists (set
// CRUSH_DATA_REAL_DATA_DIR to point at one) and under -short.
//
// Stats runs day-filtered on purpose: an all-time aggregation DISTINCTs
// every message row ever written, which on a production-sized database
// (700k+ messages) under a live Crush writer starves for minutes. The day
// filter exercises the same SQL paths at bounded cost.
func TestAllAPIOnRealDatabase(t *testing.T) {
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

	sessions, err := db.Sessions(ctx, SessionFilter{Limit: 20})
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}

	var totals sweepTotals

	totals.partKinds = make(map[string]int)

	for _, session := range sessions {
		sweepRealSession(t, db, session, &totals)
	}

	if _, err := db.Stats(ctx, StatsFilter{Day: sessions[0].CreatedAt}); err != nil {
		t.Fatalf("Stats(day): %v", err)
	}

	if missing := db.Schema().MissingColumns(); len(missing) > 0 {
		t.Logf("real database missing columns (reads degrade): %v", missing)
	}

	t.Logf(
		"real database at %s: %d sessions, %d messages, %d parts, part kinds %s, %d graph nodes, %d read-file paths, %d todo lists",
		dataDir,
		len(sessions),
		totals.messages,
		totals.parts,
		sortedHistogram(totals.partKinds),
		totals.graphNodes,
		totals.readFilePaths,
		totals.todoLists,
	)
}

// decodedPartKind names a decoded part for the sweep histogram. UnknownPart
// keeps its discriminator in the name so pass-through attachments and
// corrupt payloads stay distinguishable from genuinely new part types.
func decodedPartKind(part Part) string {
	switch typed := part.(type) {
	case TextPart:
		return partText
	case ReasoningPart:
		return partReasoning
	case ToolCallPart:
		return partToolCall
	case ToolResultPart:
		return partToolResult
	case FinishPart:
		return partFinish
	case ShellCommandPart:
		return partShellCommand
	case UnknownPart:
		return "unknown:" + typed.Type
	default:
		return "unknown"
	}
}

// TestPartDiscriminatorsCensusShape is the parts-envelope drift tripwire, the
// TestDecodeTodosCensusShape equivalent for the `{type,data}` envelope: it
// scans the raw parts entries of a real database's most recent messages —
// before decode, because a new upstream discriminator would decode as
// UnknownPart without a peep, which is exactly the silent-drift hole this
// closes — and fails when a discriminator outside the known set appears.
// Skipped without real data and under -short.
func TestPartDiscriminatorsCensusShape(t *testing.T) {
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

	census, err := censusPartDiscriminators(context.Background(), db.handle)
	if err != nil {
		t.Fatalf("census parts: %v", err)
	}

	if unknown := census.unknownKinds(); len(unknown) > 0 {
		t.Fatalf(
			"unknown part discriminators %v in %s (histogram %s) — Crush added part types this library does not decode; extend decodePart and knownPartKinds",
			unknown,
			dataDir,
			sortedHistogram(census.kinds),
		)
	}

	t.Logf(
		"parts census at %s: %d entries, kinds %s, %d unparseable rows, %d bytes, complete=%t",
		dataDir,
		census.entries,
		sortedHistogram(census.kinds),
		census.unparseable,
		census.bytes,
		!census.truncated,
	)
}
