# AGENTS.md — go-crush-data

Typed, read-only Go library for Crush local session data (`projects.json` +
per-data-dir `crush.db`). Public MIT repo. Extraction of logic previously
duplicated in crush-daily (collector) and the mindwalk fork (adapter/crush).

## Commands

```bash
# Canonical full gate — ALWAYS with pipefail; plain pipes mask lint exit codes
set -o pipefail
go build ./... && go vet ./... && go test -race -shuffle=on ./... \
  && go tool golangci-lint run --timeout=5m ./... && nix flake check \
  && nix develop --command actionlint && scripts/check-doc-links.sh

go build ./...        # no GOEXPERIMENT needed (stdlib encoding/json v1 by design)
go test ./...         # fixtures are generated per-test; no committed binary testdata
go test -race ./...   # CI runs this (CI adds -shuffle=on); add -count=2 to catch order-dependent flakes
go tool golangci-lint run --timeout=5m ./...  # THE lint command — byte-identical to CI's (go.mod tool pin)
nix flake check       # build + format
nix run .#lint        # convenience wrapper, DIFFERENT binary than CI's — do not gate on it alone (see tooling gotchas)
nix run .#test        # race test via nix
CRUSH_UPSTREAM_DIR=/tmp/crush-upstream scripts/check-upstream-drift.sh  # pinned-crush migrations vs capability guard + schema snapshot
scripts/check-upstream-drift.sh --self-test  # proves the drift negative path fires (doctored fixture)
scripts/check-upstream-status.sh   # filing-campaign thread states + G1/G2 verdict (T35 daily pass)
scripts/check-root-package-main.sh # no `package main` outside scripts//cmd/ (CI runs it too)
scripts/verify-all.sh              # ONE command: full gate + drift guard + real-data sweeps (summary table)
go run ./scripts/genschema -migrations <clone>/internal/db/migrations  # regen docs/storage-schema-*.sql after a pin bump
scripts/check-vendor-hash.sh  # local copy of the CI go.sum↔vendorHash drift guard (run after every go get / go mod tidy)
scripts/check-doc-links.sh    # markdown links + file:line citations in root docs resolve (runs in CI)
go test -cover ./...         # coverage number for FEATURES.md (docs-health cadence)
```

## Upstream verification cadence

On every new charmbracelet/crush **stable** release: bump the pin at the top
of `scripts/check-upstream-drift.sh`, run it, probe or document-exempt every
new column/table, re-run the real-data sweeps, and refresh the schema
snapshot. The full step list lives in
[`docs/dev/upstream-verification.md`](docs/dev/upstream-verification.md).
Last verified: **v0.104.0 @ cb76d94d** (2026-12-01: `messages.model_name`,
`disabled_skills`/`enabled_skills`, and the `sub_agent_report` part).

## Docs-health cadence (T33)

Run a docs-health pass (TODO_LIST ↔ FEATURES ↔ CHANGELOG ↔ reality sync;
annotate stale status reports) after **every release** and after **any
session that touches 50+ list items**. The 2026-08-16 proposal for this
rule never landed, and the 2026-09-08 audit found a Critical split brain
that had lived 3 weeks after the last "full sync" — the absence of a
cadence rule was the root cause. A pass takes minutes; skipping it is how
documentation rots silently.

## Architecture (single root package `crushdata`)

| File                                                | Role                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| --------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| discover.go                                         | projects.json registry + `crush projects --json` CLI fallback (stderr capture) + dedupe (many paths → one data_dir)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| db.go                                               | read-only open (`mode=ro&_txlock=immediate` + `busy_timeout(5000)` + `query_only(1)` pragmas, 1 conn) + ErrDatabaseNotFound/ErrUnsupportedSchema                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| schema.go                                           | capability probing via pragma_table_info — THE drift defense                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| sessions.go                                         | SessionFilter{ByID, Day, ParentID, RootOnly, Limit} + capability-substituted SQL                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| parts.go                                            | sealed Part interface: Text/Reasoning/ToolCall/ToolResult/Finish/ShellCommand/Unknown; strict `DecodeParts` vs tolerant `decodeParts` (bad entry → UnknownPart)                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| rows.go                                             | `collectRows[T]` generic: iterate rows, scan each into T, collect, verify `rows.Err()` — the one row-collection path every query uses                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| messages.go (+ `messages_since.go`, `readfiles.go`) | Messages(sessionID) ordered by insertion (`rowid` — NOT `created_at, id`: message IDs are UUIDv4 random, so id order is arbitrary within a same-second created_at tie; verified inversion-free against created_at on real DBs); tolerant part decode (bad entry → UnknownPart, unparseable array → nil Parts); IterMessages (iter.Seq2) streams the same rows via the shared scanMessage; `MessagesSince`/`IterMessagesSince` are the same read as a keyset page (`rowid > cursor`), `LastMessageRowID` hands out the watermark (covering-index MAX, verified with EXPLAIN QUERY PLAN), and every row carries `Message.RowID`; ReadFiles |
| agents.go                                           | AgentGraph: ONE `WITH RECURSIVE` query per subtree (CTE generates rows through depth 65 so the cap still errors) + in-memory preorder; depth cap 64; flat fallback pre-column                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| stats.go                                            | day aggregates; model-breakdown CTE has the double-count trap — see comment there                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| todos.go                                            | Todo/TodoStatus + DecodeTodos: decodes Session.Todos raw JSON; shape pinned by a real-data census                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |

Non-Go surfaces: `scripts/check-vendor-hash.sh` (drift guard),
`scripts/check-upstream-drift.sh` (migration-set + schema-snapshot guard,
with `--self-test` doctored fixture), `scripts/genschema` (generates the
schema snapshot from pinned migrations), `scripts/check-upstream-status.sh`
(filing-campaign monitor), `scripts/check-upstream-release.sh` (opens the
verification-cadence issue on new stable releases; driven by the
upstream-drift workflow's release-notice job), `scripts/check-root-package-main.sh`
(CI build-breaker guard), `scripts/verify-all.sh` (single-command full
verification), `.github/workflows/` (ci, release, fuzz, bench,
flake-update, upstream-drift — all tagged to pinned action SHAs),
`docs/benchmarks/baseline-benchmarks.txt`
(benchstat baseline for the bench.yml trend; regenerate via
`go test -bench . -count=6 | tee …`), `example_test.go` (runnable examples),
`docs/storage-schema-v0.104.0.md` + `.sql` (per-release verified schema
snapshot; guarded by `TestFixtureSchemaMatchesUpstreamSnapshot`),
`docs/upstream-filings.md` (ledger of everything filed on other repos),
`docs/ecosystem-implementation-review.md` (source-verified comparison of
every known Go tool reading crush data — 2 of 6 inherited the
milliseconds-comment lie as `time.UnixMilli` date bugs; both fixed by
our one-line PRs openusage#357 + mnemo#22 on 2026-09-08), and
`docs/upstream-read-access-discussion-draft.md` (authored record of the
posted charmbracelet/crush discussion #3740 — Ideas, 2026-09-08; do not
re-post). `scripts/censusprobe/` is machine-local scratch tooling (T10
parts-type canary; prints by design, registry path defaults to
GlobalDataDir, override via CENSUSPROBE_REGISTRY) — it is
path-excluded in `.golangci.yml` for print/style rules; do NOT "fix" its
fmt.Print calls, and never put `package main` files in the repo root
(they break the single-package `crushdata` build —
`scripts/check-root-package-main.sh` and CI now catch this).

## Critical decisions

- **stdlib `encoding/json` v1, NOT v2**: jsonv2 still requires
  GOEXPERIMENT=jsonv2 in Go 1.26; a public library must not force the flag on
  consumers (mindwalk upstream would break). Revisit when jsonv2 graduates.
- **Day filters format the time in its own location** (`f.Day.Format(DateOnly)`),
  matching crush-daily's historical semantics for number parity.
- **Stats SQL is ported verbatim** from crush-daily's collector; the parity
  test (`TestStatsParityWithCrushDailySQL`) re-runs the old SQL and requires
  identical numbers. Do not "improve" the SQL without updating that contract.
- **Timestamps are unix seconds** (crush migration comment lies about
  milliseconds). Zero/negative → zero time.Time.
- Sessions dedupe keeps the most-recently-accessed Path per DataDir.
- **`OpenContext(ctx, dir)` is the real API**; `Open` delegates with
  `context.Background()`. Cancelation surfaces as `context.Canceled`.
- **`Session.Todos` is `json.RawMessage`** — byte-identical pass-through of
  upstream JSON; consumers decode it themselves. NULL → nil. BREAKING vs
  the old plain string; do not re-stringify.
- **Schema probes surface errors strictly**: a corrupt/unreadable DB returns
  the probe error, NOT `ErrUnsupportedSchema` (that error means specifically
  "recognized schema, missing capability columns"). Pinned by tests.
- **Accepted art-dupl clones (do not "fix")**: (1) the `costExpr := "0…"`
  capability-gating blocks in sessions.go/stats.go/agents.go — the sites
  need different string pairs (aliased/plain/qualified), so a helper would
  just restate the conditional; (2) the `dayFilter, args := dayArgs(day)` +
  QueryContext shape shared by fillTitlesAndHistogram/fillHourHistogram —
  the shared logic already lives in `dayArgs`, and unifying the two distinct
  queries would take more parameters than the duplicated lines.
- **The incremental cursor is `messages.rowid`, never a timestamp**
  (`MessagesSince`/`IterMessagesSince`/`LastMessageRowID`, `MessageRowID`).
  `created_at` holds whole seconds, so a `created_at > cursor` filter drops
  every message written in the cursor's own second — permanently, since the
  cursor only moves forward. Cursor 0 reads the whole session; a consumer
  that withholds rows resumes from the last row it released, so withheld
  rows come back rather than vanishing. The distinct `MessageRowID` type
  exists so a timestamp cannot be passed where a rowid belongs — the bug
  class stump-wtf/agent-trace#22 hit in its own adapter, where the fix was
  this same column. Added 2026-10-15 on that thread's ask (their
  maintainer's stated condition for reconsidering adoption of this library).

## Process rules (truth discipline)

- **Verify-then-annotate**: never write "green"/"done" into any doc before
  the verification command exited 0 in the same session. Annotations
  record verification; they do not substitute for it.
- **Diff daemon commits before trusting their messages**: parts of this
  history are auto-generated commits whose subjects misdescribe their
  diffs (one claims "No library API surface changed" over the breaking
  `Session.Todos` change). Run `git show <sha>` before repeating any claim
  taken from a subject line. CHANGELOG.md, not `git log`, is the record of
  what shipped.
- **Concurrent sessions are normal** (an auto-commit daemon plus multiple
  agents work this tree simultaneously). Before editing a file, re-read it
  (`git status` + view) — a stale read is the #1 edit-failure cause, and a
  foreign diff is not yours to revert. Make surgical, additive edits;
  never `git restore`/revert work you did not author; when two sessions
  converge on the same task, keep the better result and integrate rather
  than overwrite. `scripts/verify-all.sh` re-establishes a known-green
  baseline after any interleaved foreign change.
- **External-filing checklist** (every PR/Issue/Discussion/comment on
  another repo; the filing campaign's hard-won rules):
  1. verify-then-file — confirm every claim against source in THIS session
     before writing it into the body;
  2. no forward promises in bodies ("will follow up with X" rot the moment
     priorities shift — link what exists or say nothing);
  3. edit-after-posting is a required step: re-read the posted body and fix
     rendering/description drift immediately;
  4. re-verify every cross-claim (links, states of other PRs, numbers) in
     the FINAL body immediately before posting;
  5. record what was filed where in `docs/upstream-filings.md`, and track
     responses via `scripts/check-upstream-status.sh` (TODO_LIST T35).

## Tooling gotchas

The full list is [`docs/dev/tooling-gotchas.md`](docs/dev/tooling-gotchas.md).
The five that bite hardest:

- `go.sum` and the flake `vendorHash` are coupled; `scripts/check-vendor-hash.sh`
  catches local drift. Gate lint on `go tool golangci-lint run` (CI's binary),
  never `nix run .#lint`.
- `nix flake check` only sees git-tracked files: commit new `.go` files before
  judging flake health.
- Windows is a first-class CI leg: fake CLIs re-exec the test binary, never a
  `/bin/sh` script; escape Windows paths in JSON fixtures.
- Never `git commit --amend` here (HEAD is often a pushed daemon commit), and
  never chain `git add`/`commit` behind a guard in `&&`.
- gosec suppressions live in `.golangci.yml` exclusions, never line nolints.

## Storage facts

Reverse-engineered against the pinned release; full evidence in
[`docs/dev/storage-facts.md`](docs/dev/storage-facts.md). Essentials: registry
is `<global>/projects.json` (`CRUSH_GLOBAL_DATA` → XDG → `~/.local/share/crush`),
DB is `<data_dir>/crush.db` with `sessions`/`messages`/`read_files` plus
unread `files`, MCP and skill-override tables; parts are a `{type,data}`
envelope with 9 discriminators (v0.104.0); column timestamps are unix
**seconds**; todos are `{content, status, active_form}`. An unknown part
discriminator on real data means upstream added a type: extend `decodePart`
and `knownPartKinds` (that tripwire is what surfaced `sub_agent_report`).
