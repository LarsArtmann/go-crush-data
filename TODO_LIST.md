# TODO List

Short- and mid-term improvement tasks, ranked by impact. Completed items are
deleted from this file — their record lives in [CHANGELOG.md](CHANGELOG.md).
Long-term ideas live in [ROADMAP.md](ROADMAP.md).

Items carry stable IDs (`T1`, `T2`, …). Cite them as `TODO_LIST T3` in status
reports and annotations. New items take the next free number; IDs are never
renumbered, and deleting an item retires its ID for good.

## Medium

- Nothing yet.

## Low

- [ ] **T49** Extend the RELEASING.md release checklist (2026-11-05 retro):
      add a FEATURES-row existence check before tagging, move the citation
      sweep into the cut step itself, and re-check the pkg.go.dev banner ~30
      min after publishing (the re-verification the v0.2.0-era checklist
      lacked). Source: docs/status/archived/2026-11-05_07-21_release-v0.6.0-cut-and-phase-g-verdict-fix.md §f 13.
- [ ] **T50** `scripts/verify-all.sh`: add an explicit `--with-census` flag
      instead of the env-only `CRUSH_DATA_REAL_REGISTRY` opt-in. 10m.
      Source: docs/status/archived/2026-11-05_07-21_release-v0.6.0-cut-and-phase-g-verdict-fix.md §f 21.
- [ ] **T51** Regenerate the bench baseline (`go test -bench . -count=6 |
      tee docs/benchmarks/baseline-benchmarks.txt`, exclusive machine) after
      the sqlite 1.61.0 bump + wider SELECT lists, then benchstat it against
      the v0.6.0 numbers via `go run golang.org/x/perf/cmd/benchstat@latest`
      (benchstat is not in nixpkgs) and record the deltas.
      Source: docs/status/archived/2026-11-05_07-21_release-v0.6.0-cut-and-phase-g-verdict-fix.md §f 25 + docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md §f 11.
- [ ] **T52** Rewrite `tableColumns` in schema_snapshot_test.go over
      in-memory SQLite `pragma_table_info` instead of the DDL text parser.
      Source: docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md §f 15.
- [ ] **T53** `scripts/verify-all.sh`: add an opt-in `-count=2` test flag to
      catch order-dependent flakes (AGENTS recommends it ad hoc).
      Source: docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md §f 20.
- [ ] **T54** release.yml: add a pkg.go.dev-fetch + proxy `@latest` version
      assertion step (verify pkg.go.dev renders the new version before the
      release is announced). Source: docs/status/archived/2026-09-08_18-53_v040-release-session-status-and-self-review.md §f 4.
- [ ] **T55** Encode the release sequence as a release script under `scripts/`, ending
      with the docs-health reminder (RELEASING.md is the prose; the script
      is the enforcement). Source: docs/status/archived/2026-09-08_18-53_v040-release-session-status-and-self-review.md §f 6.
- [ ] **T56** Godoc examples (cheap godoc polish for the probe + streaming
      surface): `ExampleSchema_MissingCapabilities`; the streaming variant
      example `ExampleDB_IterMessagesSince`; and a summary-skip demo inside
      `ExampleDB_Messages`. Source: docs/status/archived/2026-09-08_17-43_resume-origin-red-triage-summary-fields-t15.md §f 21/22 + docs/status/archived/2026-11-05_06-44_messages-since-incremental-api-and-gate-repairs-status-self-review.md §f 30.
- [ ] **T57** Pin the `initial.sql` content hash in
      `scripts/check-upstream-drift.sh` (name-only match today) and extend
      `--self-test` to prove the new guard fires — an in-place
      initial-migration edit upstream is the known blind spot.
      Source: docs/status/archived/2026-11-05_07-21_release-v0.6.0-cut-and-phase-g-verdict-fix.md §f 5.
- [ ] **T58** Run `nix flake check --all-systems` on a CI arm runner
      (aarch64/darwin are uncovered locally; needs a runner-budget call).
      Source: docs/status/archived/2026-09-08_15-33_filing-campaign-status-and-self-review.md §f 38.
- [ ] **T59** Add a fixture with a pre-existing `files` table row (the table
      exists in the fixture DDL but is never populated) to prove fixture
      fidelity end-to-end. Source: docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md §f 35.
- [ ] **T60** Re-point root-doc `file:line` citations that the 2026-12-01
      file splits invalidated (messages.go:238, types.go:111, parts.go:9,
      agents.go:23 now land on blank/moved lines; doc-links checks bounds,
      not truth). Source: docs/status/archived/2026-11-05_06-44_messages-since-incremental-api-and-gate-repairs-status-self-review.md §f 33.
- [ ] **T61** Root-cause the docs formatter (dprint markdown) eating spaces
      after inline-code spans — the annotate gate's F/spacing findings keep
      regrowing; fix config or pin an upstream dprint issue.
      Source: docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md §f 21.
- [ ] **T62** AGENTS.md process-rule batch (next AGENTS-touching session):
      root-cause prose only after the authoritative command exits 0; the T39
      pre-write checkpoint (`git log --oneline --since=10min` before each
      write batch); a session-claims convention; the session-start date
      ritual (`run date`, reconcile the env header); restart the LSP when
      stale diagnostics persist; name `TestPartDiscriminatorsCensusShape` in
      the real-data rule line. Sources: docs/status/archived/2026-09-08_17-43_resume-origin-red-triage-summary-fields-t15.md §f 12/13, docs/status/archived/2026-09-08_17-45_todo-backlog-execution-and-self-review.md §f 25/26/40/46, docs/status/archived/2026-11-05_06-44_messages-since-incremental-api-and-gate-repairs-status-self-review.md §f 40.
- [ ] **T77** Re-run the heavy whole-registry census on the current tree
      (`CRUSH_DATA_REAL_REGISTRY=<global dir> go test -run
      TestPartDiscriminatorsCensusRegistry -timeout 45m .`): the 2026-09-08
      all-time histogram predates the sqlite 1.61.0 bump and the
      `sub_agent_report` part; the per-DB census on 2026-12-01 already
      confirmed the nine-discriminator set, so this is the all-registry
      confirmation. 45m — `realdata_test.go` `TestPartDiscriminatorsCensusRegistry`.
      Source: docs/status/archived/2026-11-05_06-44_messages-since-incremental-api-and-gate-repairs-status-self-review.md §f 25.
- [ ] **T63** README fixes: bump "Requires Go 1.26" to the go.mod floor 1.27;
      add the honest version-support claim (initial schema through the drift
      pin, probe-gated degradation); re-audit the schema-claims annotations
      against the current pin; mention `OpenContext` + `Todos` raw JSON in
      the Design bullets. Sources: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md §f 15 + docs/status/archived/2026-09-08_05-08_upstream-task-execution-and-harvest.md §f 23 + docs/status/archived/2026-08-15_22-44_roadmap-t1-t4-execution-status.md §f 16.
- [ ] **T64** FEATURES.md bench-trend row still says the 33d454d
      root-package fix is "pending push" — stale since 2026-09-08; refresh
      to the observed-green wording (the trend is green daily).
- [ ] **T70** AGENTS.md architecture table: name the v0.6.0/v0.7.0 fields
      (`Session.Channel`, Prism, `Message.ModelName`) in the sessions.go /
      messages.go rows. Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md §f 45.
- [ ] **T71** Process: write the next status report at session end, not on
      request. Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md §f 50.
- [ ] **T72** Promote the annotation completeness check (`grep -L '~~'`)
      into a real script under `scripts/` instead of ad-hoc awk.
      Source: docs/status/archived/2026-09-08_16-17_docs-health-full-audit-harvest-annotate.md §f 8.
- [ ] **T73** release.yml: support `workflow_dispatch` dry-run triggering
      (the release workflow has no manual dry-run mode).
      Source: docs/status/archived/2026-08-15_22-44_roadmap-t1-t4-execution-status.md §f 14.
- [ ] **T74** Quarterly hygiene sweep: review `//nolint` directives for
      staleness (nolintlint keeps them honest, but the reasons rot).
      Source: docs/status/archived/2026-08-15_22-44_roadmap-t1-t4-execution-status.md §f 47.
- [ ] **T75** check-doc-links: define a convention for citing
      not-yet-created artifacts (T13-style snapshot docs trip the gate).
      Source: docs/status/archived/2026-09-08_05-08_upstream-task-execution-and-harvest.md §f 25.
- [ ] **T76** Run `nix fmt` after every CHANGELOG.md edit (markdown is in
      dprint scope; 1m habit). Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 37.
- [ ] **T6** Mine nightly fuzz artifacts for corpus seeds — nightly runs
      exist and are green since 2026-08-17 (observed 2026-09-08: latest
      five runs success; first local fuzz sessions run 2026-09-08,
      2×3.8M execs clean). ongoing — `.github/workflows/fuzz.yml`
- [ ] **T7** Pin GitHub action versions via Renovate once the app is
      installed (depends on T1). 10m — `.github/workflows/*.yml`
- [ ] **T80** Unify `knownPartKinds` with the part-constant list so the
      real-data tripwire cannot drift from the decoder's discriminators. 15m —
      `realdata_test.go`. Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 42.
- [ ] **T81** Generate the fixture DDL columns from the pinned schema snapshot
      instead of hand-editing them at every pin bump. 1h — `testutil_seed_test.go`.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 43.
- [ ] **T82** Bump crush-daily to v0.7.0 once the tag is out
      (go-ecosystem-upgrade) and confirm its `MessagePartStats` switch gets a
      `SubAgentReportPart` case. 20m — crush-daily's go.mod.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 14.
- [ ] **T83** `annotate.go check-rows --strict` over the 8 older archived
      reports with untouched or partly struck tables (2026-08-15 … 2026-09-08):
      classify each PARTIAL row or ledger-mark it. 30m — `docs/status/archived/`.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 45.
- [ ] **T85** Move the AGENTS.md Critical-decisions prose that CHANGELOG
      already records into `docs/dev/` (headroom under the 220-line budget).
      20m — `AGENTS.md`.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 44.
- [ ] **T86** Re-verify the external claims in
      `docs/ecosystem-implementation-review.md` (dated 2026-09-08): every
      cited tool's date handling and adoption state. 20m.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §f 48.
- [ ] **T87** `scripts/check-root-package-main.sh`: also reject untracked
      `zz_*` scratch test files, or make the daemon skip them. 20m.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §e 2.
- [ ] **T88** `scripts/check-vendor-hash.sh`: add a mode that picks the last
      flake.nix-touching commit itself, closing the no-arg blind spot. 20m.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §e 4.
- [ ] **T89** `.github/workflows/flake-update.yml` pushes straight to master
      because GitHub
      refuses PR creation for the bot. Restore the PR path if the owner
      grants "Actions can create PRs" (`.github/workflows/flake-update.yml`); until
      then the commit-to-master path is
      proven (run 46849476463, 2026-12-02). Owner decision.
      Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §g 3.

## External (waiting on GitHub UI, schedules, or upstream)

- [ ] **T78** Watch the ubuntu-26 runner migration
      (actions/runner-images#14748): `.github/workflows/ci.yml` and `.github/workflows/cross-platform.yml` use
      the moving `ubuntu-latest` / `windows-latest` / `macos-latest` labels;
      pin or adapt when the default image changes (Go 1.27 + sqlite are
      pure Go, so the expected blast radius is small). Re-check on the next
      red ubuntu leg. Source: docs/status/archived/2026-11-05_01-48_upstream-v0.99.0-verification-and-read-api-status.md §f 14.

- [ ] **T1** Install/enable the Renovate app (config validates; inert until
      the GitHub App is installed). The nix manager stays disabled
      (`f679a90`) — the monthly flake-update workflow owns flake.lock;
      re-evaluate the overlap only if Renovate ever lands. 5m — `renovate.json`
- [ ] **T35** Monitor upstream responses (mnemo#22 first) to the 2026-09-08 filing
      campaign — daily pass is one command:
      `scripts/check-upstream-status.sh` (thread states + G1/G2 verdict;
      2026-12-01: crush#3576 MERGED, openusage#357 MERGED (G1 gate
      UNBLOCKED — Phase G adoption suggestion for openusage drafted in the
      campaign plan, needs user go-ahead), mnemo#22 still open (G2 gate),
      #3740 quiet, crush#3580/#3581 still open). Also in the daily sweep:
      reply to maintainer responses within 24h: address openusage#357 /
      mnemo#22 reviewers if comments appear, send the crunch#22 monitor reply
      (G3, offer a registry-reading patch if invited); deja-vu#2949;
      occasional crush-tmux re-check for a natural thread. Run Phase G once mnemo merges too — `docs/upstream-filings.md`
      is the ledger.
- [ ] **T79** Mindwalk: push the `sdk/go-crush-data` branch and open the
      upstream PR adopting this library in the adapter/crush fork (needs a
      user go-ahead before posting). 15m — `docs/upstream-filings.md`.
      Source: docs/status/archived/2026-09-08_18-53_v040-release-session-status-and-self-review.md §f 7.
- [ ] **T36** Re-open stump-wtf/agent-trace#22 now that its stated
      precondition is met: an incremental read
      (`MessagesSince`/`IterMessagesSince`/`LastMessageRowID`/`MessageRowID`,
      CHANGELOG `[0.5.0]`, shipped 2026-10-29) is what the maintainer named as
      the reason to reconsider adopting this library. Their mirror is
      bot-managed since 2026-10-13 ("copied to the project's canonical
      tracker"), so the note belongs on the canonical tracker, not the
      mirror. Also open there: the standing invitation to patch the
      adapter's silent `continue` (surface unreadable databases via its
      existing `Diagnostics()`). Needs a user go-ahead before posting. 15m —
      `docs/upstream-filings.md`

## Parked (plan-level, tracked in the ecosystem plan — not this repo)

- (repo: cue-policy) allow `matrix:` with an allowlisted `os` list in
  ci.yml so the windows/macos legs can return from `.github/workflows/cross-platform.yml`.
  Source: docs/status/archived/2026-12-01_19-57_upstream-v0.104.0-buildflow-sweep-and-docs-archive.md §e 7.
- (repo: crush-daily) HTML report: Domain-style prose paragraph summarising
  the day's pending todos. Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 12.
- (repo: crush-daily) add a real-data collect test script,
  scripts/real-data-collect-test.sh, under its scripts/ dir (crush-daily
  backlog item; its e/4). The same script is the real-data cross-check of
  our Stats numbers vs the crush-daily collector on the same DB (consumer
  contract).
  Sources: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 17, docs/status/archived/2026-09-07_21-59_upstream-v0.92.0-storage-verification.md §f 20.
- (repo: crush-daily) make the report's TodoStats panel sortable (completed
  vs pending vs in-progress order; report.templ).
  Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 18.
- (repo: crush-daily) `--todo-stats`/`--part-stats` flags for
  `crush-daily insights` to restrict the LLM prompt to the new breakdowns.
  Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 20.
- (repo: crush-daily) mark the cross-project prompt's stats section
  `// experimental` so a future LLM-output regression is visible.
  Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 29.
- (repo: crush-daily) verify `c055855`'s "lost" import-grouping fix is not
  needed under current treefmt; if it is, file treefmt-nix upstream.
  Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 38.
- (repo: crush-daily) retire the pinFamilyHTTPStatus / RecoverHandler
  request-ID TODO entries once that version ships.
  Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 39.
- (repo: crush-daily) the two `nolint:exhaustruct` zero-value fallbacks are
  a smell; restructure the domain.TodoStats/MessageStats constructors
  instead. Source: docs/status/archived/2026-08-16_08-50_todo-t8-adoption-in-crush-daily.md §f 46.
- Upstream PR to cosmtrek/mindwalk for the `sdk/go-crush-data` branch
  (Stream X T24; needs user go-ahead to push).
- charmbracelet/crush read-access Discussion: POSTED 2026-09-08 as
  [discussion #3740](https://github.com/charmbracelet/crush/discussions/3740)
  (Ideas; body verified). Follow-ups tracked as TODO_LIST T35.
