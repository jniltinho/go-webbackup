# Tasks

## 1. Upgrade

- [x] 1.1 `go get github.com/labstack/echo/v5@v5.5.0` and `go mod edit -go=1.27.5`; `go.sum` updated
- [x] 1.2 Check each v5.5.0 behaviour change against `cmd/` and `internal/` (design decision 1)

## 2. Verify

- [x] 2.1 `make check` passes (gofmt, go vet, vp check, go test, vp test)
- [x] 2.2 `make build-prod` builds; the binary starts and `/health` answers (needs Redis and the worker, so checked in the container)

## 3. Release

- [x] 3.1 `CHANGELOG.md`: v0.1.1 entry
- [x] 3.2 Commit, push, tag v0.1.1 and GitHub Release per `.claude/skills/create-release/SKILL.md`
