# Design

## Context

The console serves HTTP(S) through `echo.StartConfig{...}.Start` (`cmd/serve.go`) with a `*tls.Config` built by
`server.TLSConfig`, which sets `Certificates` itself. Echo v5.5.0 lists six behaviour changes.

## Decisions

### 1. Upgrade without code changes

Each v5.5.0 behaviour change was checked against the code (`grep` over `cmd/` and `internal/`):

| v5.5.0 change | Used here? |
|---|---|
| `StartTLS` no longer adds the certificate to the caller's `TLSConfig` | No: we pass `TLSConfig` with `Certificates` already set and never call `StartTLS` with certificate files |
| `JSONP` wraps the writer for custom serializers | No `JSONP`, no custom `JSONSerializer` |
| `Stream` status sent with first write | No `Context.Stream` |
| CSRF `ErrorHandler` on `Sec-Fetch-Site` | No CSRF middleware |
| Nil embedded pointer allocated during binding | No embedded pointer in bound structs |
| `Router.Remove` keeps `RouteNotFound` routes | No `Remove` |

The fixes we benefit from (context reset clearing pooled path values, case-insensitive `Content-Type` in
`BindBody`) need nothing from us; the `Flush`-in-`Before` overflow does not apply (no `Response.Before` callback).

### 2. Go patch version

The `go` directive moves to 1.27.5 so `actions/setup-go` (which reads `go-version-file: go.mod`) builds release
binaries with the current patch. The Dockerfiles use `golang:1.27-bookworm`, a moving tag, and stay as they are.

## Risks

- A behaviour change we missed: mitigated by the full test suite (`make check`) and a start of the container
  image before the release.
