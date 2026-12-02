# Tooling gotchas

Moved verbatim from `AGENTS.md` on 2026-12-01 to keep that file short. Every
entry was learned the hard way; read this before touching the flake, the
lint gate, the test fixtures, or git history.

## Tooling gotchas

- **go.sum and flake.nix vendorHash are coupled**: refreshing dependencies
  without updating `vendorHash` breaks `nix flake check` (bit twice:
  2026-08 dependency refresh, and 2026-09-08 when a daemon-split
  `go mod tidy` (`214bb22`) changed the module set without a hash bump —
  caught by CI, fixed from the mismatch error's "got:" value).
  `scripts/check-vendor-hash.sh` FAILS on local working-tree drift but is
  ADVISORY in CI (`BASE_REV` arg): the range heuristic fires on real
  drift AND on vendor-set-neutral go.mod edits, so only the nix flake CI
  job proves it.
  The no-argument mode also cannot catch "HEAD itself is inconsistent"
  (it compares the working tree to HEAD); only `nix flake check` proves the
  committed state.
- **The flake pins the Go toolchain explicitly (`pkgs.go_1_27`), and it has
  to**: `nixpkgs`' default `go` is 1.26.8 while go.mod's floor is `go 1.27`,
  and every nix surface runs with `GOTOOLCHAIN=local`, so a missing pin fails
  hard ("go.mod requires go >= 1.27") rather than downloading a toolchain.
  The pin covers the devShell, the `test`/`lint` apps, AND
  `buildGoModule` (via `.override { go = ... }`) — the package build has its
  own go-modules layer. Symptom history: a 2026-10-01 daemon commit raised
  the go directive alone and broke `nix flake check`, `nix develop`,
  `nix run .#test` and `nix run .#lint` for two weeks unnoticed; BuildFlow's
  `go-version-auto-configure` provider detects exactly this drift
  (`buildflow -s go-version-auto-configure`, may be run in this
  non-BuildFlow-covered repo) and its suggestion was the fix applied on
  2026-10-15. Whenever `go.mod`'s floor moves, move the flake pins with it in
  the same commit, then repair `vendorHash`.
- **`github.com/gobwas/glob` must stay at v0.2.3** — and nothing imports it:
  it is in go.mod only because `go tool golangci-lint` builds from this
  module's own dependency graph, and the linters golangci-lint pins
  (`depguard` v2.2.1, through golangci-lint v2.14.0) use the `glob.Glob`
  interface that glob v1.0.0 removed. Bumping it to v1.0.0 makes
  `go tool golangci-lint` fail to compile ("undefined: glob.Glob") — a red
  lint leg with no hint in our own code. Seen 2026-10-05 → 2026-10-15; the
  commit message described it as a harmless indirect bump because `go build`
  never compiles the tool. Lift the pin only when a golangci-lint release
  ships a depguard that compiles against glob v1.0.0 — check the depguard
  version inside the pinned golangci-lint build after each lint-tool bump.
- **CI's coverage gate measures the library package only** (`-coverpkg=.`
  in ci.yml): Go ≥1.22 emits no-test-file packages (our `scripts/`
  scratch tooling) into `-coverprofile` at 0%, dragging the merged total
  from 88.3% to ~69.5% (red CI, 2026-09-08). Do not remove the flag
  without excluding scripts from the profile some other way.
- **`nix flake check` only sees git-tracked files**: untracked `.go` files
  are invisible to the flake's source filter, producing misleading
  "undefined: ..." build errors. Commit new files before judging flake health.
- **Examples/tests live in-package** (`package crushdata`): depguard forbids
  an external `_test` package importing the module. `example_test.go` is
  in-package too.
- **benchstat is NOT in nixpkgs**: use
  `go run golang.org/x/perf/cmd/benchstat@latest`.
- **Windows is a first-class CI leg — tests must not assume POSIX**:
  fake CLIs re-exec the test binary via `TestMain` + env vars
  (`fakeCLI` in `discover_test.go` — never a `/bin/sh` script, which would
  force a Windows skip and hide real breakage, the v0.2.0 lesson); Windows
  paths embedded in JSON need backslash escaping (`jsonString` — a raw
  `C:\Users\...` breaks the decoder; pinned by `TestJSONString`); premises
  that only hold on POSIX (chmod-000 unreadability) need an explicit
  `runtime.GOOS` guard with the reason, not a silent skip.
- **Workflow steps need `defaults.run.shell: bash`**: the windows-latest
  default is PowerShell, which splits `-flag=file` arguments differently
  and broke the coverage step once.
- **Two lint binaries diverge: `nix run .#lint` is NOT CI's lint.** CI runs
  `go tool golangci-lint run --timeout=5m ./...` (go.mod `tool` pin);
  the nix lint app is a different build. Seen 2026-09-08: nix lint reported
  0 issues while all three CI legs went red on 3 goconst findings
  (`todos`/`messages` literals from the todos-probe work). Gate on the
  go-tool command — it is byte-identical to CI. This also resolves the old
  "goconst occurrence counting" mystery (2026-08-16 07:47 report f/10):
  it was binary/version skew, not counting mechanics; note goconst's
  per-string counts shift as you extract constants (fixing `messages`
  pushed `sessions` over the threshold in the same run).
- **Lint per file while writing tests** (`golangci-lint run <file>_test.go`),
  not after a large batch — but NOT for multi-file test packages: per-file
  linting splits cross-file helpers (typecheck "undefined: openFixture"
  false positives), so lint the whole package when helpers are shared;
  per-file is safe for non-test files. And never trust `cmd | tail`
  without `pipefail`.
- **golangci-lint's cache can serve ANOTHER tree's findings**: linting a
  copy of the repo (same module path) right after linting the original
  reported the original's absolute paths and findings as if they were the
  copy's (seen 2026-08-16: a cache-hit G701 that a clean-cache rerun could
  not reproduce). `golangci-lint cache clean` before judging lint results
  across trees or claiming reproducibility.
- **gosec suppressions live in `.golangci.yml` exclusions, never line
  nolints**: gosec's G7xx taint findings fire non-deterministically across
  runs and platforms (root cause: `maxCallerEdges` + unordered CHA edges,
  tracked upstream as securego/gosec#1712; our data point:
  securego/gosec/issues/1712#issuecomment-5305416042), and a sleeping
  finding turns its `//nolint:gosec` "unused" (nolintlint → red leg).
  Config-level file+rule-ID exclusions are platform-stable; keep the
  rationale as a plain comment at the site.
- **Never `git commit --amend` in this repo** — HEAD is frequently a daemon
  commit that is ALREADY PUSHED (daemon + concurrent sessions share the
  branch). Seen 2026-11-05: a `&&` chain died at the doc-links guard (the
  `git add` never ran), the follow-up `git commit --amend` silently adopted
  the daemon's pushed commit and rewrote remote history locally until a
  `git reset --soft origin/master` + recommit healed it. Always create new
  commits, and check `git log -1` (Daemon trailer? pushed?) before any
  history-modifying command.
- **Don't chain `git add`/`commit` behind a guard command in `&&`**: when
  `scripts/check-doc-links.sh` fails first, the staging silently never
  happens and later edits look committed when they are not. Run the guard as
  its own step, then stage and commit as verified separate steps (the guard
  reads the working tree, so running it before staging is fine).
- **LSP diagnostics can outlive their fix**: a stale `nolintlint` warning on
  `discover_test.go` persisted for a whole session after the underlying
  issue was repaired (2026-09-08 17:05 report) — the editor kept showing a
  problem the authoritative command no longer reported. Re-run
  `go tool golangci-lint run` (or restart the LSP) before trusting a
  diagnostic, and never annotate a report from a stale diagnostic.
- **`gh --commit=<short-sha>` returns empty results**: gh's commit filters
  want the full SHA; a short SHA silently yields zero runs (the 2026-08-16
  `gh run watch` 404 from an empty short-SHA query). Pass the full
  40-character SHA or filter client-side.
- **The auto-detected real-data dir is usually the LIVE one** (the session
  running the test writes to it): `TestAllAPIOnRealDatabase` once saw
  `IterMessages` stream one part more than `Messages` for the same message
  count (2026-12-01). The pair is now re-read up to three times and only a
  persistent disagreement fails (`messagesAgreeAcrossShapes`); a count
  mismatch that appears once on a live DB is a writer race, not a bug.
- **`docs-gates freshness` matches on co-occurring tokens, and a living line
  feeds only one report item**: rewording a TODO row flipped two green gates
  on 2026-12-01 (the row was the only match for two different archived
  items). Keep the report's exact nouns (`scripts/real-data-collect-test.sh`,
  `knownPartKinds`) on the TODO line, give each harvested item its own line,
  and judge candidate lines with `docs-gates freshness . --pre-flight` before
  landing them.
- **Regenerate bench baselines only on an exclusive tree**: an interleaved
  foreign change (daemon commit, concurrent session) between the
  `-count=6` run and the `tee` poisons the trend's baseline. Let
  `scripts/verify-all.sh` re-establish a known-green tree first (the
  AGENTS.md concurrent-session rule), then regenerate.
- **On resume, run `nix flake check` first**: it is cached-cheap on an
  unchanged tree and surfaces daemon-committed drift in minute 5 instead of
  minute 100 (2026-09-08 17:43 resume report, e/1) — before writing any
  narrative from a possibly-stale tree.

## BuildFlow findings that are deliberate non-fixes (2026-12-01)

Every entry below was judged against the current `buildflow` binary and left
as is on purpose; re-verify before "fixing" one.

- **`go-auto-upgrade` suggests `samber/lo`** (`lo.Map`, `lo.SliceToMap`,
  `lo.GroupBy`, …): the module's recorded contract is zero weight beyond
  `modernc.org/sqlite` (ROADMAP "No fsnotify"), so the stdlib loops stay.
- **`erraudit` "returns bare error interface"**: advisory only — the tool
  itself recommends keeping the idiomatic `error` return; callers classify
  with `errors.Is` against the wrapped sentinels in `errors.go`.
- **`flake-meta-checker` wants `mainProgram` and `maintainers`**: the
  package is a Go library with no binary, and there is no nixpkgs maintainer
  handle for the owner.
- **`golangci-lint-auto-configure` recommends `gohumanize`**: the linter is
  not part of the pinned golangci-lint build; adopting it needs a custom
  plugin build, which the go.mod `tool` pin (byte-identical to CI) forbids.
- **`go-structure-linter` wants `examples/` and `internal/`**: the library is
  one public package by design; examples live in-package as
  `example_test.go` because depguard forbids an external `_test` package.
- **`branching-flow`** wants bit flags for `Schema`'s bool fields (public
  API, a flag word would be worse), flags `rawPart`/`UnknownPart` as
  duplicates (one is the decode input envelope, the other the pass-through
  output), and flags `panic` in `scripts/censusprobe` (scratch tooling).
- **`vulnix`** reports advisories against the nixpkgs build closure
  (binutils, curl, …), not against this module; `govulncheck` in CI is the
  dependency gate that applies.
- **`art-dupl`** clones in `*_test.go`: table-driven fixtures and
  per-capability drop tests repeat on purpose (see "Accepted art-dupl
  clones" in AGENTS.md for the two accepted library clones).
