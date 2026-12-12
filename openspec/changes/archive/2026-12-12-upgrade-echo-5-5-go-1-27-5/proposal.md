# Proposal

## Why

Echo v5.5.0 (2026-12-11) fixes a stack overflow when a `Response.Before` callback flushes (introduced in v5.4.7, the
version we ship), stops `StartTLS` from mutating the caller's `tls.Config`, sends `Stream`/`JSONP` errors to the
error handler instead of an empty success, and fixes several binding, router and middleware bugs. Go 1.27.5 is the
current patch release of the toolchain we build with. Staying on the latest patch releases of both keeps the
console on supported, fixed code.

## What Changes

- `go.mod`: `github.com/labstack/echo/v5` v5.4.7 → v5.5.0; `go` directive 1.27.4 → 1.27.5.
- No code change: none of v5.5.0's behaviour changes reaches this code (see `design.md`).
- Build images keep `golang:1.27-bookworm`, which already tracks the latest 1.27 patch; CI reads the version from
  `go.mod`.
- A new patch release, v0.1.1, with the upgrade in its notes.

## Capabilities

### Modified Capabilities

- `packaging`: states the toolchain and web framework versions the build uses.

## Impact

- Files: `go.mod`, `go.sum`, `CHANGELOG.md`.
- No API, data, configuration or console change. No new dependency (Echo v5.5.0 adds none).
