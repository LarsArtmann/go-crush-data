package crushdata

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// registryCensusDBTimeout bounds the per-database budget of the registry
// census. Healthy databases finish the byte-budgeted scan in well under 30 s
// (measured 2026-09-08: 256 MB in ~13–20 s), but registry databases are
// shared local state — a running consumer such as the mindwalk indexer holds
// every registry database open and periodically scans them, and a census
// that overlaps such a window can stall for minutes. A database that exceeds
// the budget is skipped with a log line, never a failure: the tripwire
// tolerates transient contention from local consumers while still failing
// loudly on actual drift.
const registryCensusDBTimeout = 60 * time.Second

// TestPartDiscriminatorsCensusRegistry runs the census across every database
// in a real registry: set CRUSH_DATA_REAL_REGISTRY to the global data
// directory holding projects.json. Each database contributes its most
// recent messages (see partCensusWindow; CRUSH_DATA_CENSUS_FULL=1 scans
// everything), so even the local registry's multi-gigabyte database finishes
// in seconds. Intended for upstream-verification sessions (the AGENTS.md
// cadence), not the standard real-data pass; budget enough wall time for the
// whole registry (go test -timeout 30m for 300+ databases). Fails on any
// unknown discriminator, and fails rather than pass vacuously when not a
// single database could be read.
func TestPartDiscriminatorsCensusRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("registry census (slow) in -short mode")
	}

	t.Parallel()

	globalDir := os.Getenv("CRUSH_DATA_REAL_REGISTRY")
	if globalDir == "" {
		t.Skip("registry census (heavy); set CRUSH_DATA_REAL_REGISTRY to the global data dir to run it")
	}

	ctx := context.Background()

	projects, err := DiscoverProjects(ctx, DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	aggregate := partCensus{kinds: make(map[string]int)}
	databases, skipped := 0, 0

	for _, project := range projects {
		dbCtx, cancel := context.WithTimeout(ctx, registryCensusDBTimeout)

		db, err := OpenContext(dbCtx, project.DataDir)
		if err != nil {
			cancel()

			if errors.Is(err, context.DeadlineExceeded) {
				skipped++

				t.Logf("skipping %s: open exceeded %s (likely local-consumer contention)",
					project.DataDir, registryCensusDBTimeout)
			} else {
				t.Logf("skipping %s: %v", project.DataDir, err)
			}

			continue
		}

		census, err := censusPartDiscriminators(dbCtx, db.handle)

		cancel()

		_ = db.Close()

		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				skipped++

				t.Logf(
					"skipping %s: census exceeded %s (likely local-consumer contention)",
					project.DataDir,
					registryCensusDBTimeout,
				)

				continue
			}

			t.Fatalf("census %s: %v", project.DataDir, err)
		}

		databases++
		aggregate.entries += census.entries
		aggregate.unparseable += census.unparseable
		aggregate.bytes += census.bytes
		aggregate.truncated = aggregate.truncated || census.truncated

		for kind, count := range census.kinds {
			aggregate.kinds[kind] += count
		}
	}

	if databases == 0 {
		t.Fatalf(
			"census read no databases under %s (skipped %d) — a vacuous pass would defeat the tripwire",
			globalDir,
			skipped,
		)
	}

	if unknown := aggregate.unknownKinds(); len(unknown) > 0 {
		t.Fatalf(
			"unknown part discriminators %v across %d databases (skipped %d) — Crush added part types this library does not decode; extend decodePart and knownPartKinds",
			unknown,
			databases,
			skipped,
		)
	}

	t.Logf(
		"registry census at %s: %d databases (skipped %d), %d entries, kinds %s, %d unparseable rows, %d bytes, complete=%t",
		globalDir,
		databases,
		skipped,
		aggregate.entries,
		sortedHistogram(aggregate.kinds),
		aggregate.unparseable,
		aggregate.bytes,
		!aggregate.truncated,
	)
}

// TestPartDiscriminatorsCensusDetectsUnknown pins the tripwire's failure mode
// on a fixture, so CI proves fail-loud behavior on every platform without
// real data: a synthetic discriminator must surface in unknownKinds while
// known and typeless entries must not.
func TestPartDiscriminatorsCensusDetectsUnknown(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, func(handle *sql.DB) {
		insertSession(t, handle, "session", "", "Session", 1, fixtureBase, fixtureBase)
		insertMessage(t, handle, "message", "session", "assistant",
			`[{"type":"text","data":{"text":"hi"}},{"type":"hologram","data":{"fov":90}},{"data":{"no":"type"}}]`,
			fixtureModel, "", fixtureBase)
	})

	db, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	census, err := censusPartDiscriminators(context.Background(), db.handle)
	if err != nil {
		t.Fatalf("census parts: %v", err)
	}

	if got := census.kinds["text"]; got != 1 {
		t.Fatalf("text count = %d, want 1 (histogram %s)", got, sortedHistogram(census.kinds))
	}

	if got := census.kinds[""]; got != 1 {
		t.Fatalf("typeless count = %d, want 1 (histogram %s)", got, sortedHistogram(census.kinds))
	}

	unknown := census.unknownKinds()
	if len(unknown) != 1 || unknown[0] != "hologram" {
		t.Fatalf("unknownKinds() = %v, want [hologram]", unknown)
	}
}

// realIncrementalWindow bounds the deep-cursor check in
// TestMessagesSinceAgainstRealDatabase: the sampled cursor sits this many rows
// before the session's newest row, so the read stays a bounded tail even on a
// session holding hundreds of thousands of messages.
const realIncrementalWindow = 2000
