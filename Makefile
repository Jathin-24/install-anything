# Common developer tasks. Works with GNU make on Linux, macOS and WSL.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
PKG      = github.com/Jathin-24/install-anything/internal/version
LDFLAGS  = -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT)

.PHONY: build run test vet fmt install clean web-build web-lint

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ia ./cmd/ia

run:
	go run ./cmd/ia $(ARGS)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

install:
	CGO_ENABLED=0 go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/ia

clean:
	rm -rf bin dist

web-build:
	cd web && npm ci && npm run build

web-lint:
	cd web && npm run lint

.PHONY: dist smoke e2e

# Cross-compiled binaries + checksums.txt in ./dist
dist:
	VERSION=$(VERSION) scripts/build-dist.sh

# Safe checks (add REAL=1 to also install/remove jq for real)
smoke:
	scripts/smoke-test.sh $(if $(REAL),--real,)

# Real installs on several Linux distros (needs Docker)
e2e:
	tests/e2e/docker-e2e.sh
