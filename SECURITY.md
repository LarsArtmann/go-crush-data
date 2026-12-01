# Security Policy

## Reporting a Vulnerability

This library is read-only: it opens SQLite databases in `mode=ro` and never
writes. The attack surface is small (file reads, JSON parsing, one exec
call for the CLI fallback).

To report a vulnerability, open a private GitHub Security Advisory
(<https://github.com/LarsArtmann/go-crush-data/security/advisories/new>).
Include a minimal reproduction and the affected version. You will receive a
response within 72 hours.

## Supported Versions

Only the latest minor release receives security fixes. This library is
read-only and carries one direct dependency (`modernc.org/sqlite`), so an
advisory is normally closed by cutting a new minor version that bumps it;
consumers on an older minor are asked to upgrade rather than wait for a
patch release.

## Security Practices

- **Read-only by construction.** Databases open with `mode=ro`, `_txlock=immediate`,
  `busy_timeout`, and `query_only`; every test asserts that a write through
  the handle fails.
- **Parameterized SQL only.** Every query binds its arguments; no user
  input is ever concatenated into SQL.
- **One direct dependency.** `go.mod` requires only `modernc.org/sqlite`
  (CGO-free); `govulncheck` runs on every CI push and `scripts/verify-all.sh`
  runs the dependency guard locally.
- **Untrusted input stays parsed, not executed.** The parts and todos JSON
  is decoded with the standard library; a malformed entry degrades to an
  `UnknownPart` instead of failing the read.
- **Pinned actions.** Every GitHub Action is pinned to a commit SHA, and
  workflows declare least-privilege permissions.
- **Release integrity.** Releases are annotated tags on a commit whose CI
  matrix is green on all platforms (see `RELEASING.md`).

## Scope

- **In scope**: any input that causes a panic, crash, or unexpected file
  read in the library's public API (`Open`, `OpenContext`,
  `DiscoverProjects`, `ParseProjectsOutput`, `DecodeParts`).
- **Out of scope**: the Crush application itself (report upstream), the
  `modernc.org/sqlite` driver (report upstream), behavior documented as
  a known limitation in `extractJSONObject`'s comment.
