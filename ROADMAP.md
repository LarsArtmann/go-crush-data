# Roadmap

Long-term direction and raw ideas. Items graduate to [TODO_LIST.md](TODO_LIST.md)
when they become actionable and bounded. This file records _why_, not _when_.

## Direction

This library is the community drift sentinel for Crush's undocumented local
data. The roadmap optimizes for: correctness under schema drift, zero
friction for downstream consumers (crush-daily, mindwalk), and boring
infrastructure that fails loudly before shipping.

Standing pinned invariants (each guard-tested): dedupeProjects
zero-timestamp sorts last, `Session(byID)` → `ErrSessionNotFound`,
`ReadFiles` empty-path filtering, combined `Day + Limit` filter
composition, `Models`/`Providers` DISTINCT ORDER BY, DiscoverProjects
DataDir ordering, messages legacy-schema NULL substitution, and summary
rows count inclusively (`is_summary_message` day-filter semantics pinned
by `TestSummaryMessagesAreCounted`).

Pinned test names (grep-able): TestDiscoverProjectsGlobalDataDirEnvIsADirectory
(CRUSH_GLOBAL_DATA must be a directory),
TestDiscoverProjectsToleratesUnknownRegistryKeys (unknown top-level keys
tolerated), TestDiscoverProjectsCLIFailure (the CLI-failure error names the
binary), TestPartDiscriminatorsCensusShape,
TestMessagesSinceAgainstRealDatabase.

Maintainer surfaces beyond code: CODEOWNERS, SECURITY.md (reporting
policy), RELEASING.md, `docs/upstream-filings.md` — the non-library files
release and filing work touches.

## Raw ideas (not yet actionable)

- Two live candidates below (`IterSessions`, `ReadFileVersions`). The last
  three graduates (typed todos decoding, streaming message iteration,
  registry watching) landed on 2026-08-16: the first two as `DecodeTodos`
  and `DB.IterMessages` (CHANGELOG `[0.3.0]`), the third as a
  documented consumer-side pattern
  ([recipes/registry-watching](docs/recipes/registry-watching.md)).

- **`IterSessions`** — iterator parity with `IterMessages` for registries
  whose session lists are too large to materialize. Only worth it once a
  consumer hits thousands of sessions per data dir; `SessionFilter.Limit`
  covers current consumers. Source: docs/status/archived/2026-09-07_21-59_upstream-v0.92.0-storage-verification.md (f)19.
- **Exposing `files`-table snapshots (`ReadFileVersions`)** — upstream still
  writes file snapshots (v0.92.0 internal/history/file.go), the initial
  migration carries the table, and this library deliberately does not read
  it. Graduate only when a consumer asks for versioned file content.
  Source: docs/status/archived/2026-09-07_21-59_upstream-v0.92.0-storage-verification.md (f)34.
- **Filing-campaign playbook** — distill the 2026-09-08 campaign
  (fork → fix → PR → receipts → Discussion → adoption, with the
  verify-before-filing gates) into a reusable doc. Graduates when a
  second campaign actually starts; until then the campaign plan file
  is the record. Source:
  docs/status/archived/2026-09-08_filing-campaign-plan.md.
- **CI real-data sweep against a seeded fixture DB** — run the
  `TestAllAPIOnRealDatabase` sweep shape in CI against a checked-in
  fixture so the sweep logic is exercised without local data. Source:
  docs/status/archived/2026-09-08_05-08_upstream-task-execution-and-harvest.md (f)39.
- **`SessionFilter.ByChannel`** — filter sessions by their `channel` value
  once real data shows non-NULL channels are common enough to matter.
  Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md (f)21.
- **`Channel` as a typed domain (enum)** — only if the upstream write-site
  read (TODO_LIST T-census of values) proves a small closed set; pairs with
  that verification. Source: docs/status/archived/2026-11-05_07-21_release-v0.6.0-cut-and-phase-g-verdict-fix.md (f)14.
- **Registry-level APIs** — list all discovered DBs + per-DB health; the
  census tooling does this ad hoc today; a supported surface needs a
  consumer. Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md (f)33.
- **`Schema.Coverage()`-style helper** — a typed view of probed-vs-missing
  capabilities for user-facing warnings (the example prints raw lists).
  Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md (f)43.
- **`MissingTables()`** — the non-breaking sibling of `MissingColumns` for
  whole-table drift. Source: docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md (f)37.
- **Optional typed `DecodeSessionTodos`** — a convenience decoder over
  `Session.Todos`; the RawMessage pass-through stays the default contract.
  Source: docs/status/archived/2026-09-08_18-53_v040-release-session-status-and-self-review.md (f)23.
- **`TodoStatus` as a typed enum** — the constants are string-typed today;
  a typed enum would catch typos at compile time (needs the language
  feature to stabilize). Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md (f)42.
- **Pin the cross-session rowid-order evidence as a test** — the 52,569-
  message inversion replication from agent-trace#22 ran ad hoc; a pinned
  test would guard the rowid-ordering contract. Source:
  docs/status/archived/2026-09-08_05-08_upstream-task-execution-and-harvest.md (f)40.
- **Courtesy note to `observer`** — deepest third-party parts parser; not
  in the campaign plan's contact list, so it never got a G3-style
  touchpoint. Source: docs/status/archived/2026-09-08_15-33_filing-campaign-status-and-self-review.md (f)13.
- **Pre-push hook** running doc-links + vendor-hash guards — considered;
  weak fit for a daemon-commit repo (hooks do not fire on auto-commits).
  Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md (f)27.

## Open questions (need a product-scope call)

- None open. (The summary-fields question below was decided 2026-09-08 and
  shipped; see CHANGELOG `[0.4.0]`.)

## Recorded decisions

- **Incremental reads are a keyset cursor over `rowid` (decided and shipped
  2026-10-15).** `MessagesSince`/`IterMessagesSince` take a `MessageRowID` and
  return the rows after it; `LastMessageRowID` hands out the watermark;
  `Message.RowID` reports the position each row came from. The alternative on
  the table was the `(created_at, id)` composite cursor inherited from the
  adapter bug report that prompted this (stump-wtf/agent-trace#22): `id` is
  UUIDv4, so it is deterministic but arbitrary within a second, and a
  `created_at`-only cursor silently drops every message written in the
  cursor's own second. A rowid needs no interface change in any consumer's
  parser, is the same column the ordering uses, and cannot tie — and the
  cursor's distinct type (`MessageRowID`, not `int64`) makes the
  wrong-cursor mistake a compile error. Pure addition to the surface:
  crush-daily and mindwalk are unaffected.
- **Summary fields are public API (decided 2026-09-08, shipped same day).**
  `Session.SummaryMessageID` and `Message.IsSummaryMessage` are exposed
  probe-gated rather than keeping the surface minimal: the data is real but
  rare (~0.1% of messages, ~3.6–4.1% of sessions on two production-sized
  databases), consumers reconstructing context need exactly this pair to
  skip or specially render compaction summaries, and counting semantics
  stay inclusive (pinned by `TestSummaryMessagesAreCounted`) — the exposure
  changes no numbers. Precedent question this closed:
  docs/status/archived/2026-09-07_21-59_upstream-v0.92.0-storage-verification.md (g)2/(f)10.

## Recorded non-decisions (anti-drift)

These were consciously evaluated and rejected. Do not re-litigate without
new information.

- **No in-library watching — including a `watch/` sub-module.** A direct
  fsnotify-class dependency would betray the zero-weight contract (see "No
  new dependencies" below). A sub-module would honor that contract but buys
  nothing: the entire glue is ~30 lines of recipe, and watching _policy_
  (debounce, filtering, what to do on event) is not worth pinning as API
  while zero consumers want typed registry events. The verified recipe
  stands in for both:
  [recipes/registry-watching](docs/recipes/registry-watching.md).
  Decided 2026-08-16; the sub-module variant explicitly re-rejected same
  day after evaluating it. Revisit when a real consumer wants a live loop
  (e.g. agent-trace adopting this library for tailing). The data half of
  that loop now exists as the incremental reads recorded above (2026-10-15);
  the non-decision here is about _watching_, and it is unchanged.
- **No DOMAIN_LANGUAGE.md.** The domain is small and fully captured in
  doc.go plus type doc comments; a separate glossary would drift from them.
  Revisit if the type count doubles.
- **No stats-SQL rewrite, ever unilaterally.** The parity contract with
  crush-daily is law; see CONTRIBUTING.md before touching `stats.go`.
- **No new dependencies.** The whole point is being the cheap, boring,
  zero-CGO reader. modernc.org/sqlite is the only allowed weight.
- **No config surface.** It is a read-only library; options structs cover
  legitimate variation without env vars or files.
- **No live coverage badge.** The static "≥85% enforced" badge states the
  invariant; CI uploads the exact HTML report as an artifact for anyone who
  wants the number. A live badge would add an account/endpoint dependency
  for zero enforcement value.
- **No branch protection on master.** Required CI status checks would also
  block direct pushes, which is how this repo works (local auto-commit
  daemon + manual pushes). The adopted guard instead is RELEASING.md
  precondition 4: a tag may only be cut once all matrix legs are green on
  origin. Decided 2026-08-16; revisit if the workflow moves to PRs.
