# go-webbackup — build, test and package.
APP     := go-webbackup
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X go-webbackup/internal/server.Version=$(VERSION)
IMAGE   ?= ghcr.io/jniltinho/go-webbackup:latest

.PHONY: deps frontend build build-prod dist archives test check docker run

deps: ## Go modules and the frontend's packages
	go mod download
	cd frontend && npm ci --no-audit --no-fund

frontend: ## build the console into web/dist (embedded in the binary)
	cd frontend && npx vp build

build: ## bin/go-webbackup for this machine
	CGO_ENABLED=0 go build -ldflags "-X go-webbackup/internal/server.Version=$(VERSION)" -o bin/$(APP) .

build-prod: frontend ## the release binary: console embedded, stripped, reproducible paths
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) .

dist: ## release archives for Linux amd64 and arm64 in dist/, built inside Docker (no Go or Node needed here)
	docker build -f Dockerfile.build --build-arg VERSION=$(VERSION) --output dist .

archives: ## the same archives with the local Go, from an already built web/dist (what Dockerfile.build runs)
	mkdir -p dist
	for arch in amd64 arm64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) . && \
		tar -czf dist/$(APP)_$(VERSION:v%=%)_linux_$$arch.tar.gz -C dist $(APP) -C .. README.md config.toml.example || exit 1; \
	done
	cd dist && unlink $(APP) && sha256sum *.tar.gz > checksums.txt

test: ## Go and frontend unit tests
	go test ./...
	cd frontend && npx vp test

check: ## what CI checks: format, vet, lint, tests
	@test -z "$$(gofmt -l cmd internal main.go web)" || { gofmt -l cmd internal main.go web; echo "gofmt: files above need formatting"; exit 1; }
	go vet ./...
	cd frontend && npx vp check
	$(MAKE) test

docker: ## the all-in-one image
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

run: docker ## build the image and start it on http://localhost:8080
	docker compose up -d
