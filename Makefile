BINARY   := vivat
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.1)
COMMIT   := $(shell git rev-parse --short HEAD 2>/dev/null)
DATE     := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  := -s -w \
	-X github.com/vivat-ai/vivat/internal/version.Version=$(VERSION) \
	-X github.com/vivat-ai/vivat/internal/version.Commit=$(COMMIT) \
	-X github.com/vivat-ai/vivat/internal/version.Date=$(DATE)

.PHONY: build test vet fmt fmt-check fixtures tidy clean npm-build web-install web-build web-dev

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/vivat

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal

fmt-check:
	@out=$$(gofmt -l ./cmd ./internal); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# Regenerate the test fixtures under plugin-packages/ from internal/manifests/.
fixtures:
	python3 scripts/gen-plugin-fixtures.py

npm-build:
	node scripts/build-npm.mjs

# Embedded web dashboard (sources in web/, build output committed under
# internal/webui/dist so `go build` and releases do not need node).
web-install:
	cd web && npm ci

web-build:
	cd web && npm run build

web-dev:
	cd web && npm run dev

tidy:
	go mod tidy

clean:
	rm -rf bin
