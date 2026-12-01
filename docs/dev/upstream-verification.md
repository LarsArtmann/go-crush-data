# Upstream verification cadence

Moved verbatim from `AGENTS.md` on 2026-12-01 to keep that file short; it is
the procedure behind the `crush_ref`/`crush_sha` pin in
`scripts/check-upstream-drift.sh`.

## Upstream verification cadence

On every new charmbracelet/crush **stable** release (not nightly):

1. bump `crush_ref`/`crush_sha` at the top of `scripts/check-upstream-drift.sh`
   to the new tag/commit,
2. run the script (clones the pinned release and diffs its non-initial
   migrations against the guard list in `schema_drift_test.go`),
3. on drift: probe or document-exempt every new column/table, extend the
   guard list, re-run `go test -run TestUpstreamMigrationColumnsAreProbedOrExempt .`,
4. re-run the real-data sweeps (`TestAllAPIOnRealDatabase` on the largest
   local registry DB, plus the parts-discriminator census:
   `CRUSH_DATA_REAL_REGISTRY=<global dir> go test -run
   TestPartDiscriminatorsCensusRegistry -timeout 45m .` — 45m because
   contention from a running indexer makes per-DB 60s skips accumulate;
   a 30m run sank that way on 2026-09-08) and update the
   last-verified tag below,
5. refresh the schema snapshot and its doc:
   `go run ./scripts/genschema -migrations <clone>/internal/db/migrations
   > docs/storage-schema-<version>.sql` (rename to the new version), extend
   the fixture DDL until `TestFixtureSchemaMatchesUpstreamSnapshot` passes,
   and update `docs/storage-schema-<version>.md`.

A weekly CI job (`.github/workflows/upstream-drift.yml`) runs the drift
script, and its `release-notice` job opens a tracking issue automatically
when a new stable release lands — the cadence has a trigger, not just a
memory.

Last verified: **v0.104.0 @ cb76d94d** (2026-12-01, pin jumped v0.99.0 →
v0.104.0). Drift found and handled: `messages.model_name` (v0.101.0,
promoted to probed: `Message.ModelName`), two skill-override config tables
`disabled_skills`/`enabled_skills` (v0.101.0, document-exempt, unread), and
a ninth parts discriminator `sub_agent_report` (v0.100.0, surfaced by the
`TestPartDiscriminatorsCensusShape` tripwire on real data, now decoded as
`SubAgentReportPart`) plus `text.context` (v0.100.0) and
`tool_call.started_at_ms` / `tool_result.finished_at_ms` (v0.102.0, unix
milliseconds, unlike every column timestamp). `projects.json` is
written atomically behind a `projects.json.lock` since v0.100.0 (this
library only reads it). Todos shape unchanged.

Previous verification: **v0.99.0 @ e38655a** (2026-11-04, cadence run for issues
#2/#4/#5/#6/#8/#10/#11 — pin jumped v0.92.0 → v0.99.0 in one pass). Drift
found and handled: 4 prism columns + sessions.channel (promoted to probed,
read API: `Message.Prism*`, `Session.Channel` — the CHANGELOG's `[0.6.0]` section), 2
MCP config tables (document-exempt, unread), 1 index-only migration
(invisible to the extractor by design), and the initial migration's
timestamp comments CORRECTED upstream in v0.93.1 — exactly our crush#3576
fix shipping (diff v0.92.0..v0.93.1 is comment-only; the initial migration
is otherwise stable since project start, so one pin covers every DB version
in between). Parts envelope re-verified in source at e38655a: same 8
discriminators; todos shape unchanged (content/status/active_form). The
weekly CI job also self-tests the guard (`--self-test`) and diffs the
generated schema snapshot.

Optional: `CRUSH_DATA_REAL_DATA_DIR=<dir> go test -run 'TestAllAPIOnRealDatabase|TestStatsParityWithCrushDailySQLOnRealDatabase|TestPartDiscriminatorsCensusShape'` opens a real crush.db read-only (`TestAllAPIOnRealDatabase` sweeps every read API; its Stats is day-filtered by design — all-time Stats DISTINCTs the whole messages table and starves on production-sized DBs under a live writer; skipped under `-short`). Or run everything at once via `scripts/verify-all.sh`. Re-run after ANY source change — not just scan/probe code (a stats.go ORDER BY once changed real-read behavior).
