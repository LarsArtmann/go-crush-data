# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Policy: only changes observable by consumers of the module get entries —
API, behavior, packaging, and CI-visible contracts. Doc-only edits
(comments, README/AGENTS/docs, plans, status reports) are not changelogged.

## [Unreleased]

### Added

- Nothing yet.

### Changed

- Nothing yet.

### Fixed

- Nothing yet.

## [Unreleased]

### Added

- Nothing yet.

### Changed

- Nothing yet.

### Fixed

- Nothing yet.

## [0.7.0] - 2026-12-01

### Added

- `SubAgentReportPart` — the result a detached subagent reports back
  (`{label, output, failed, model}`), which Crush writes as the
  `sub_agent_report` parts discriminator since v0.100.0 on a user-role
  message. Before this release those entries decoded as `UnknownPart`;
  the parts census tripwire caught the new discriminator on real data.
- `TextPart.Context` (text sent to the model ahead of the prompt, v0.100.0)
  and `TextPart.Hidden` (a generated continuation that is not shown as
  typed input).
- `ToolCallPart.StartedAtMs` and `ToolResultPart.FinishedAtMs` — the tool
  timing Crush records since v0.102.0, in unix milliseconds (unlike the
  column timestamps, which are seconds); 0 on rows that predate them.
- `Message.ModelName` — the resolved display name of the model at the time
  the message was created (the `messages.model_name` column Crush added in
  v0.101.0), read through a probed capability like the Prism fields, so
  databases that predate the column keep working. Carried by both read
  paths (`Messages` and `IterMessages`).
- `Schema.MessagesModelName`, reported by `MissingColumns` and
  `MissingCapabilities`.

### Changed

- Upstream verification pin moved from v0.99.0 to **v0.104.0** (commit
  `cb76d94d`): the drift guard list covers the two migrations that landed
  between them (`messages.model_name`, probed; the `disabled_skills` /
  `enabled_skills` config tables, document-exempt and unread), and the
  generated schema snapshot is `docs/storage-schema-v0.104.0.sql`.
- CI is split into the `CI` workflow (ubuntu: guards, coverage, lint,
  govulncheck, flake check) and the `Cross-platform` workflow (windows and
  macos test legs), so `.github/workflows/ci.yml` satisfies the fleet workflow policy while
  the platform matrix keeps running. Releases require both green.
- The monthly flake-lock workflow commits its verified bump to `master`
  directly instead of opening a pull request, which GitHub rejected with
  "Resource not accessible by integration".

## [0.6.0] - 2026-11-05

### Added

- `Session.Channel` — which surface the session was created through (the
  `sessions.channel` column Crush added in v0.97.0, e.g. `"ide"`); `""` when
  the database predates the column or the row leaves it NULL. Read through a
  probed capability like `SummaryMessageID`, so old databases keep working
  unchanged.
- `Message.PrismModelID`, `Message.PrismModelName`,
  `Message.PrismHypercreditSavings`, and `Message.PrismDollarSavings` — the
  Prism attribution and savings columns Crush added in v0.93.1 (set on Hyper
  turns served through a Prism model, from the X-Prism-* response headers).
  Every other message leaves them NULL, and all four read as the zero value
  there, matching the `Model`/`Provider`/`FinishedAt` convention. Both read
  paths (`Messages` and `IterMessages`) carry the fields, and `AgentGraph`
  nodes carry `Session.Channel`.
- `Schema` gains the matching capability flags (`SessionsChannel`,
  `MessagesPrismModelID`, `MessagesPrismModelName`,
  `MessagesPrismHypercreditSavings`, `MessagesPrismDollarSavings`), and
  `MissingColumns`/`MissingCapabilities` report them in the stable order.

### Changed

- Upstream verification pin moved from v0.92.0 to **v0.99.0** (commit
  `e38655a`): the drift guard list now covers every migration that landed
  between them (two MCP config tables, the prism and channel columns, a
  messages index), and the generated schema snapshot is
  `docs/storage-schema-v0.99.0.sql`. Databases created by any Crush release
  from the 2025-04-24 initial schema through v0.99.0 read identically —
  verified by the capability guard, which drops each migration's columns and
  exercises every read path.

## [0.5.0] - 2026-10-29

### Added

- `MessagesSince` and `IterMessagesSince` — the incremental read a tail-style
  consumer polls with: a session's messages after a cursor, in insertion
  order. The cursor is a `messages.rowid` (`MessageRowID`), never a
  timestamp: `created_at` holds whole seconds, so a `created_at > cursor`
  filter permanently loses every message written in the cursor's own second,
  the common case while a session is live. A rowid cannot tie, so a strict
  `rowid > cursor` neither skips nor repeats a row, and it is the same column
  the ordering uses. Cursor 0 reads the whole session, identically to
  `Messages`; resuming from the rowid of the last message handled returns only
  what was appended since. Consumers that withhold rows (past an unresolved
  tool call) resume from the last row they released, and the withheld rows
  come back — re-read, never lost.
- `LastMessageRowID` — the cursor meaning "everything so far is accounted
  for", for a consumer that starts tailing a session without replaying its
  history. A covering-index seek on `messages(session_id)` (verified with
  `EXPLAIN QUERY PLAN`), 0 for a session with no messages or an unknown ID.
  The newest row may still be one Crush is streaming: a consumer that must not
  act on a partial turn holds its own cursor back, at no risk of a gap.
- `Message.RowID` (type `MessageRowID`) — every message read (full or
  incremental) now reports its rowid, the position it can be resumed from. The
  distinct type keeps a cursor from being confused with the API's other
  int64s: substituting a timestamp for a rowid compares against a column five
  orders of magnitude larger and silently loses everything in between, which
  is the failure the type makes a compile error.
- Example `ExampleDB_MessagesSince` — the full-history read plus a poll that
  streams only what was appended past the newest rowid.

### Fixed

- A 0-byte `projects.json` registry reads as "zero registered projects"
  instead of a parse error. Crush can leave the file behind empty (e.g. an
  interrupted first write); failing to parse it both errored `DiscoverProjects`
  and poisoned the CLI fallback — `crush projects --json` exits 1 on the same
  file, so discovery had no working path at all. This is what silently killed
  crush-daily's nightly collects from 2026-09-10 (registry-first discovery
  failed, fallback failed, every collect discovered 0 projects). Same
  semantics as `ParseProjectsOutput`: empty input, empty result, nil error.
- `github.com/gobwas/glob` is pinned back to v0.2.3, the version the
  golangci-lint linters are built against. The v1.0.0 bump (2026-10-05) turned
  CI's lint leg red: `depguard` (v2.2.1 — still the version golangci-lint
  requires through v2.14.0) uses the `glob.Glob` interface that v1.0.0
  removed, so `go tool golangci-lint run` stopped compiling with "undefined:
  glob.Glob". The tool is built from this module's own dependency set, so the
  bump broke it here even though no library code imports glob; the pin only
  has to satisfy the tool.
- The flake pins its Go toolchain to `pkgs.go_1_27` — devShell, the `test`
  and `lint` apps, and `buildGoModule` via `.override` — with `vendorHash`
  brought along. nixpkgs' default `go` is 1.26.8 while go.mod's floor is
  `go 1.27`, and every nix surface runs `GOTOOLCHAIN=local`, so the sandbox
  refused to build rather than downloading a toolchain. `nix flake check`,
  `nix develop`, `nix run .#test` and `nix run .#lint` had all been broken
  since the go directive moved on 2026-10-01.

## [0.4.0] - 2026-09-08

### Added

- `Session.SummaryMessageID` and `Message.IsSummaryMessage` — the summary
  metadata Crush writes when compacting a session's context: the session
  points at its summary message, and that message row is flagged. Both are
  probe-gated (`Schema.SessionsSummaryMessageID`,
  `Schema.MessagesIsSummaryMessage`, both listed by `MissingColumns` when
  absent): databases frozen before the 2025-05/2025-08 migrations read ""
  and false instead of failing. Rare on real data (~0.1% of messages,
  ~3.6–4.1% of sessions across two production-sized databases), returned
  like any other row — the flag exists so consumers can skip or specially
  render summaries without changing any count.
- `Schema.MissingCapabilities()` — the drift-warning list covering optional
  tables as well as columns (a strict superset of `MissingColumns`: column
  gaps first, then `read_files` when the table is absent). Pure addition;
  `MissingColumns` is unchanged.
- `Schema.SessionsTodos` reports whether the `sessions.todos` column exists
  (upstream added it on 2025-08-12). Databases frozen before that migration
  no longer fail reads; `Session.Todos` is nil and `MissingColumns` lists
  `sessions.todos`.
- `Message.UpdatedAt` — the row's last-write time. The column rides the
  initial messages schema (upstream keeps it fresh with an AFTER UPDATE
  trigger), so no capability probe is needed.
- Parts-envelope drift tripwire, the todos-census equivalent for the
  `{type,data}` envelope: env-gated real-data tests census the raw part
  discriminators of recent messages (before decode — a new upstream part
  type would otherwise land in `UnknownPart` silently) and fail loudly on
  any discriminator outside the pinned v0.92.0 set.
  `TestPartDiscriminatorsCensusShape` covers one database
  (`CRUSH_DATA_REAL_DATA_DIR`), `TestPartDiscriminatorsCensusRegistry`
  sweeps a whole registry (`CRUSH_DATA_REAL_REGISTRY`, per-database 60s
  timeout degrading contention to a skip), and a fixture negative test pins
  fail-loud behavior in CI. Verified 2026-09-08 across 243 registry
  databases: 5,223,870 entries, zero unknown discriminators, zero
  unparseable rows.
- Generated schema snapshot + fixture guard, killing the fixture-drift
  class: `scripts/genschema` applies the pinned upstream migrations to a
  throwaway database and dumps the resulting CREATE statements into the
  checked-in `docs/storage-schema-v0.92.0.sql`; `scripts/check-upstream-drift.sh`
  now diffs that snapshot on every run, and
  `TestFixtureSchemaMatchesUpstreamSnapshot` requires the fixture DDL to
  cover every table and column of it (the fixture gains the previously
  missing `files` table). Human-readable companion: the storage-schema
  v0.99.0 markdown snapshot under `docs/` (superseded per release by the
  snapshot of the currently pinned Crush version).
- CI hardening against known failure classes: a root-`package main` guard
  (`scripts/check-root-package-main.sh`, ubuntu CI leg) fails fast on the
  build-breaker that kept CI and the benchmark trend red for hours on
  2026-09-08; the weekly upstream-drift workflow runs the drift guard's
  `--self-test` (checked-in doctored fixture proving the drift path fires
  — an ad-hoc empty fixture once produced a vacuous "verified") and gains
  a `release-notice` job that opens a tracking issue automatically when a
  new crush stable release lands, driving the verification cadence.
- `scripts/verify-all.sh`: one command running the canonical gate + the
  drift guard (self-test and live) + the env-gated real-data sweeps with a
  per-step summary table, so a session cannot stage verification piecemeal.
  `scripts/check-upstream-status.sh` prints the filing-campaign thread
  states and the G1/G2 verdict — the daily T35 pass as a single run
  (2026-09-08 observation: crush#3576 merged; both fix PRs still open).
- Real-data Stats parity, extending the verbatim-SQL contract from
  fixtures to live databases: `TestStatsParityWithCrushDailySQLOnRealDatabase`
  (env-gated like the other real-data tests, day-filtered on the newest
  session) re-runs the collector SQL against the same database and
  requires identical numbers; verified 2026-09-08 on a live local database
  (the project's own 5 GB crush.db, day-filtered on its newest session).
  The fixture parity check is extracted into a shared helper.

### Fixed

- `Sessions`, `Session`, and `AgentGraph` selected `sessions.todos`
  unconditionally, so a database written by Crush between 2025-04-24 and
  2025-08-12 that was never reopened by a newer Crush failed with
  "no such column: todos" instead of degrading. The new todos capability
  substitutes `NULL` for the absent column. Pinned by dropping the column
  from a full-schema fixture and running the whole read API.
- `Messages` and `IterMessages` now order by insertion (`rowid`) instead of
  `(created_at, id)`. Crush generates message IDs with `uuid.New()` (UUIDv4,
  random), so within a same-second `created_at` tie the old order was
  deterministic but arbitrary — a `tool_result` could sort before its
  `tool_call`. `rowid` is the insertion counter: unique, untieable, and the
  actual order Crush wrote the rows. Verified inversion-free against
  `created_at` on a 52,569-message production database (45% of messages sit
  in same-second groups). Prompted by stump-wtf/agent-trace#22.

### Changed

- The flake `lint` app passes arguments through
  (`nix run .#lint -- --timeout=5m` now applies the flag; it was silently
  ignored — the false-belief trap hit two sessions), and the devShell gains
  `shellcheck`, clean over `scripts/`.
- The committed benchmark baseline regenerates for the first time since the
  AgentGraph `WITH RECURSIVE` rewrite: AgentGraph drops 78% vs the stale
  baseline, Messages reflects the rowid-order/tolerant-decode read path
  (-32% allocs), SessionsList carries the newer capability columns, and
  `BenchmarkIterMessages` enters the trend for the first time (streaming
  at ~4.15ms/op vs ~4.33ms/op materialized on the same fixture).
- The `golangci-lint` tool pin bumps v2.12.2 → v2.13.2 and `exhaustruct`
  renames to `exhaustruct_v5` (v5 schema: `ignore-patterns` covers the two
  structs this library constructs by field assignment, never literals).
  The `go tool` binary (byte-identical to CI) and the nixpkgs binary now
  run the same version, eliminating the two-binary deprecation divergence.
  The suite is clean under both.
- The read-only connection now sets `busy_timeout(5000)` and
  `query_only(1)` pragmas. Reads hold out up to 5s against a live
  writer's lock instead of failing fast with `SQLITE_BUSY`, and any
  accidental write statement through the handle fails even if a future
  change weakens `mode=ro`. Motivated by an ecosystem review: 2 of 6
  known Go readers of `crush.db` set `busy_timeout` for exactly this
  reason (`docs/ecosystem-implementation-review.md`).
- `DB.ReadFiles` returns paths most recently read first
  (`ORDER BY read_at DESC`), matching upstream's read_files listing; the
  previous order was unspecified.
- A capability-coverage guard pins the probe list mechanically: every
  non-initial upstream migration column/table (pinned crush v0.92.0,
  `559ec80`) must be probed or verifiably unread, enforced by dropping each
  capability from a full-schema fixture and running the whole read API
  (`TestUpstreamMigrationColumnsAreProbedOrExempt`).
  `scripts/check-upstream-drift.sh` diffs a fresh clone of the pinned
  release against that guard list; a weekly CI job runs it.

## [0.3.0] - 2026-08-16

### Added

- `DecodeTodos` decodes the raw JSON of `Session.Todos` into typed `Todo`
  values (`Content`, `Status`, `ActiveForm`). The on-disk shape is pinned
  by a census of 71,747 items across 287 real databases: every item
  carried exactly `content`, `status`, and `active_form`, with statuses
  `pending`, `in_progress`, and `completed`. Decoding stays best-effort
  under drift — unknown statuses pass through, unknown fields are ignored —
  and `Session.Todos` remains the byte-identical raw contract.
- `DB.IterMessages` iterates one session's messages (`iter.Seq2[Message,
  error]`) in the same order as `Messages`, for sessions too large to
  materialize as one slice. Failures are yielded as `(Message{}, err)`;
  breaking out of the loop releases the underlying rows.
- `docs/recipes/registry-watching.md`: a verified recipe for watching
  `projects.json` with `go-filewatcher` to react to Crush project
  additions and removals. Linux-verified via a stand-alone harness.

### Fixed

- `Messages` no longer drops a whole message's parts when a single part
  payload is corrupted: the bad entry now degrades to `UnknownPart`
  (carrying its type discriminator and raw payload) while the well-formed
  siblings survive. A parts column that is empty or not parseable as a
  whole still yields nil Parts. `DecodeParts` remains the strict
  all-or-nothing decoder for callers who need it.

### Changed

- `AgentGraph` reads the whole subagent tree with a single
  `WITH RECURSIVE` query instead of one query per node. Preorder ordering,
  sibling order, the depth cap (`ErrGraphDepthExceeded`), and the legacy
  flat fallback are unchanged; the 100-children benchmark drops from
  ~1.58ms/op to ~0.34ms/op.

## [0.2.1] - 2026-08-16

### Added

- CI hardening: the test suite runs twice per matrix leg (`-count=2`, so
  cached first-run results cannot mask repetition-sensitive failures) and a
  `go mod verify` step fails the build when the downloaded module cache does
  not match `go.sum`.
- Regression tests pinning the v0.2.0 Windows bug class: `TestQuoteJSON`
  (backslash escaping in example fixtures) and the `}`-in-trailing-noise
  decode-error case in `TestParseProjectsOutput`.

### Fixed

- The Windows test suite: v0.2.0's `windows-latest` CI leg failed on test
  code only — example fixtures embedded Windows paths as invalid JSON
  (unescaped backslashes), matrix steps assumed the runner's default shell,
  and CLI-fallback tests referenced `/bin/sh`. The library code was never
  affected; the suite now passes on all three matrix legs.

### Erratum: v0.2.0 Windows CI

The immutable `v0.2.0` tag is permanently red on its windows-latest leg.
  The failures are confined to the test suite; the library itself is correct
  on Windows. This release is the all-platform-green replacement — prefer
  `v0.2.1` on every OS.

## [0.2.0] - 2026-08-16

### Added

- `OpenContext(ctx, dataDir)`: `Open` with a caller-supplied context. The
  schema probes at open honor context cancellation; `Open` now delegates
  with `context.Background` and is behaviorally unchanged.
- CI now runs `nix flake check` in a dedicated job and shuffles test order
  (`go test -shuffle=on`), so vendorHash rot and order-dependent tests fail
  before they ship.
- `scripts/check-vendor-hash.sh`: a fast guard that fails with an actionable
  message when `go.mod`/`go.sum` changed without the flake's `vendorHash`
  being re-derived; wired into CI before the build.
- Tag-driven `Release` workflow: pushes of `v*` tags publish a GitHub
  Release whose notes are the matching CHANGELOG section.
- `ExampleDB_AgentGraph` and `ExampleDB_ReadFiles` runnable examples for
  pkg.go.dev.
- `BenchmarkMessages` and `BenchmarkAgentGraph` added to the bench trend.
- CI matrix now runs on windows-latest and macos-latest alongside ubuntu.
- Coverage HTML report uploaded as a CI artifact.
- `FuzzLoadRegistry` fuzz target for the registry file parser.

### Changed

- **Breaking:** `Session.Todos` is now `json.RawMessage` instead of
  `string`. The column holds JSON Crush writes; the library now hands it
  through byte-identical (nil for NULL) instead of pretending it is
  plain text. Decode it into whatever shape your Crush version writes.
- `Models` and `Providers` in `Stats` are now sorted ascending (added
  `ORDER BY` to the `DISTINCT` query); previously the order was undefined.
- golangci-lint and benchstat pinned via go.mod `tool` directives instead
  of `go install @version`.

### Fixed

- Schema probes no longer swallow query failures: a corrupt database or a
  canceled context now surfaces its real error from `Open` instead of
  masquerading as `ErrUnsupportedSchema`. That sentinel is reserved for
  readable schemas that genuinely predate the required tables.
- The `crush projects --json` CLI fallback broke when the CLI printed any
  log or warning line around its JSON payload (the whole combined output was
  parsed as pure JSON). `ParseProjectsOutput` now extracts the outermost
  JSON object before decoding; pure-JSON and noisy payloads both parse, and
  input without a decodable object still errors.
- `nix run .#lint` / `nix run .#test` failed with "Permission denied": the
  flake app programs pointed at the wrapper derivation directory instead
  of the executable inside `bin/`.

## [0.1.1] - 2026-08-15

### Added

- JSON tags on `Project` (`path`, `data_dir`, `last_accessed`) mirroring
  the registry's JSON shape, so marshaling a discovered project round-trips
  losslessly (v0.1.0 silently dropped these fields when encoding).

### Changed

- Refreshed tooling configuration and transitive dependencies.

### Fixed

- `SessionFilter` combinations silently returned no rows: query conditions
  and bind arguments were appended in different orders, so combining `ByID`
  with `Day` or `ParentID` swapped the SQL parameters. The query builder now
  emits each condition and its placeholder in the same branch, making the
  drift structurally impossible.
- `AgentGraph` sibling order followed `updated_at` (a reversal of the
  sessions listing order) instead of the documented creation-time preorder
  whenever the two anti-correlated. Siblings are now sorted by `created_at`
  with the session ID as a deterministic tiebreak.
- Package documentation for day filters now states the tested semantics
  (the filter value's own location) instead of claiming a pure UTC
  comparison.

## [0.1.0] - 2026-08-15

Initial release: typed, read-only access to Crush local session data,
extracted from the reading logic previously duplicated in crush-daily and the
mindwalk fork.

### Added

- **Discovery**: `DiscoverProjects` reads the `projects.json` registry first
  (XDG path resolution with `CRUSH_GLOBAL_DATA` override), falls back to
  `crush projects --json` (payload arrives on stderr), de-duplicates the
  many-paths-to-one-`data_dir` registry quirk keeping the most recently
  accessed path, and skips projects whose `crush.db` does not exist yet.
- **Read-only database access**: `Open` uses SQLite `mode=ro` with a single
  connection and Crush's own `_txlock=immediate` hint, so reads are safe
  alongside a running Crush process. Missing databases fail with
  `ErrDatabaseNotFound`.
- **Schema-drift defense**: every `Open` probes capabilities via
  `pragma_table_info` (`sessions.cost`, `sessions.parent_session_id`,
  `messages.model`, `messages.provider`, `messages.finished_at`,
  `read_files`). Absent columns read as zero values instead of failing;
  `Schema.MissingColumns()` powers user warnings. Databases without the
  required tables fail with `ErrUnsupportedSchema`.
- **Sessions**: typed `Session` reads with `ByID`, `Day` (calendar day in
  the filter time's own location, matching historical analytics semantics),
  `ParentID`, `RootOnly`, and `Limit` filters; newest first.
- **Messages**: `Messages(sessionID)` ordered by `created_at, id`, with the
  parts JSON decoded into a sealed `Part` type — `Text`, `Reasoning`,
  `ToolCall`, `ToolResult`, `Finish`, `ShellCommand`, plus `Unknown`
  passthrough so future Crush part kinds never break reads. Malformed parts
  yield nil `Parts` for that message instead of failing the session read.
- **Read files**: `ReadFiles(sessionID)` from the optional `read_files`
  table, empty on databases that predate it.
- **Agent graphs**: `AgentGraph(rootID)` walks `parent_session_id` links in
  preorder with a depth guard; degrades to the root node on pre-column
  schemas.
- **Stats**: `Stats(filter)` day aggregates — session/message counts, token
  and cost sums, distinct models/providers, top session titles, a 24-hour
  histogram, and the per-model breakdown whose CTE prevents the
  session-per-message double count. Numbers are parity-locked against the
  original crush-daily SQL by a test.
- **Testing**: generated dual-schema fixtures (current + legacy), fuzzing
  for the parts decoder, volume stress tests, race detector, 85% coverage
  gate in CI, govulncheck.

[Unreleased]: https://github.com/LarsArtmann/go-crush-data/compare/v0.6.0...HEAD
[0.7.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/LarsArtmann/go-crush-data/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/LarsArtmann/go-crush-data/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/LarsArtmann/go-crush-data/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/LarsArtmann/go-crush-data/releases/tag/v0.1.0
