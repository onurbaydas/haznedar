# Development tasks. Release binaries: scripts/release.sh (built in a container, see there).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/onurbaydas/haznedar/internal/app.Version=$(VERSION)

.PHONY: all ui build build-pam test check lint release clean

all: ui build-pam

ui:
	cd web && npm ci --no-audit --no-fund && npm run build

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/haznedar ./cmd/haznedar

build-pam:
	CGO_ENABLED=1 go build -trimpath -tags pam -ldflags '$(LDFLAGS)' -o bin/haznedar ./cmd/haznedar

test:
	go test ./...
	go vet ./...
	go vet -tags pam ./...

check: test
	cd web && npm run check
	test -z "$$(gofmt -l .)"

release:
	scripts/release.sh

clean:
	rm -rf bin dist
