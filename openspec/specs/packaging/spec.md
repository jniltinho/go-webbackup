# packaging Specification

## Purpose

Defines how the application is run and shipped: its command line, its configuration and the all-in-one container
image.

## Requirements

### Requirement: Supported toolchain and web framework

The build SHALL use the latest patch release of Go 1.27 and of Echo v5 available at release time, pinned in
`go.mod`, and a release SHALL NOT be cut while `make check` fails on them.

#### Scenario: Upgraded dependencies

- **WHEN** the module is built for a release
- **THEN** `go.mod` requires `github.com/labstack/echo/v5` v5.5.0 and declares `go 1.27.5`
- **AND** `make check` passes
