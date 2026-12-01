# Storage facts (reverse-engineered, upstream has no docs)

Moved verbatim from `AGENTS.md` on 2026-12-01 to keep that file short. This
is the evidence base for every read in the library.

**Verified against charmbracelet/crush v0.104.0 (commit cb76d94d, checked
2026-12-01; previous pin v0.99.0 @ e38655a on 2026-11-04) by reading upstream source**: every fact below matches the
upstream internal/db/migrations, internal/projects/projects.go,
internal/config/load.go (GlobalConfigData), internal/session/session.go
(Todo/TodoStatus/CreateAgentToolSessionID), and internal/message/message.go
(marshalParts/unmarshalParts). Upstream pins its schema in-source via goose
migrations + sqlc (sqlc.yaml under internal/db), which supersedes
migration-comment archaeology — and since v0.93.1 the initial migration's
comments correctly say seconds (our crush#3576 fix), matching the
update_sessions_updated_at trigger's strftime('%s','now') and the CLI's
time.Unix(CreatedAt, 0).

- Registry: `<global>/projects.json` — `{projects: [{path, data_dir,
  last_accessed}]}` (RFC3339Nano timestamps); since v0.100.0 upstream holds
  a cross-process `projects.json.lock` next to it and replaces the file
  atomically, so a reader never sees a half-written list (ignore the lock
  file; this library only reads); global dir =
  CRUSH_GLOBAL_DATA → XDG_DATA_HOME/crush → ~/.local/share/crush (Windows:
  %LOCALAPPDATA%\crush with USERPROFILE fallback), same order upstream uses.
- DB: `<data_dir>/crush.db`, tables sessions/messages/read_files **plus
  `files`** (initial migration: id, session_id, path, content, version,
  created_at, updated_at — file snapshots, intentionally not exposed here;
  the fixture DDL now declares it, guarded against the generated snapshot),
  **plus `mcp_disabled_servers`/`mcp_enabled_servers`** (v0.97.0,
  single-column config tables; document-exempt, unread), **plus
  `disabled_skills`/`enabled_skills`** (v0.101.0, same shape, unread).
  Messages also carry `model_name` (v0.101.0, the resolved display name;
  probed: `Message.ModelName`).
  Sessions also carry `summary_message_id` + `channel` (v0.97.0); messages
  carry `is_summary_message` + 4 `prism_*` columns (v0.93.1) — all READ here
  as probe-gated fields (`Session.SummaryMessageID`, `Session.Channel`,
  `Message.IsSummaryMessage`, `Message.PrismModelID/PrismModelName/
  PrismHypercreditSavings/PrismDollarSavings`; absent → zero values;
  summary share: ~0.1% of messages, ~3.6–4.1% of sessions on real data).
- Parts envelope: `[{"type":..., "data":{...}}]` with 9 upstream
  discriminators: reasoning, text, image_url, binary, tool_call,
  tool_result, finish, shell_command, sub_agent_report (v0.100.0: the result
  a detached subagent reports back, `{label, output, failed?, model?}`,
  written on a user-role message). image_url/binary pass through as
  `UnknownPart`; everything else decodes to a concrete type. Field additions
  after v0.99.0: `text.context` and `text.hidden`, `tool_call.started_at_ms`,
  `tool_result.finished_at_ms` (unix milliseconds).
- Agent child session IDs look like `messageID$$toolCallID`.
- CLI `crush projects --json` prints JSON on **stderr**.
- Todos column: JSON array of `{content, status, active_form}` items;
  statuses pending/in_progress/completed. Pinned by a census of 71,747
  items across all 287 DBs in the local registry (2026-08-16) — zero
  malformed, zero extra keys. When Crush changes the shape,
  `TestDecodeTodosCensusShape` is the tripwire.
- Parts census (2026-09-08): across 243 readable registry DBs (50k-row /
  256MiB ceilings per DB) — 5,223,870 entries, zero unparseable, zero
  discriminators outside the 8 above (image_url never observed in recent
  windows; shell_command is rare at 5). Standing tripwire:
  `TestPartDiscriminatorsCensusShape` (per-DB) and
  `TestPartDiscriminatorsCensusRegistry` (whole registry, env
  `CRUSH_DATA_REAL_REGISTRY`, per-DB 60s timeout). Slow-DB note: a running
  mindwalk holds ~250 registry DBs open; census calls overlapping its scan
  windows stall (14 skipped 2026-09-08) — transient contention, not DB
  pathologies (the same DBs census in under a second when idle, and
  busy_timeout(5000) bounds pure lock waits).
- Real consumer adoption: `crush-daily` decodes per-session todos
  (pending/in_progress/completed counts in `ProjectDailySummary.TodoStats`)
  and iterates messages via `DB.IterMessages` to count part kinds
  (`TextPart`/`ReasoningPart`/`ToolCallPart`/`ToolResultPart`/`FinishPart`/
  `ShellCommandPart`/`UnknownPart`) into
  `ProjectDailySummary.MessagePartStats`. Census-pinned shape is therefore
  exercised against production data, not just synthetic.
- Data-dir quirk seen once (2026-07-28, trashed 2026-09-08): 0-byte files
  named `crush.db?_loc=auto` / `crush.db?_loc=auto&_time_format=sqlite` —
  some Go tool passed a mattn-style DSN string as a literal file path
  (SQLite only parses `?params` with a `file:` prefix, so the whole string
  became the filename). Harmless to this library, which builds proper URIs
  (`file:%s?%s`, db.go); trash on sight.
