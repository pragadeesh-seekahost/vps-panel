# skpanel build entry points. `make help` lists targets.

VERSION ?= 0.0.0-dev
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG     := github.com/pragadeesh-seekahost/vps-panel/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
ARCHES  := amd64 arm64

STATICCHECK := honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.9.0

.PHONY: help web build release-tool test lint lint-web vuln check dist dev-agent dev-serve clean

help:
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

web: ## build the React UI into web/dist
	cd web && npm ci && npm run build

build: ## build bin/skpanel for this machine (run `make web` first to embed the UI)
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/skpanel ./cmd/skpanel

release-tool: ## build bin/skpanel-release (signing tool for the update repository)
	CGO_ENABLED=0 go build -trimpath -o bin/skpanel-release ./cmd/skpanel-release

test: ## run Go tests with the race detector
	go test -race ./...

lint: ## gofmt, go vet, staticcheck
	@test -z "$$(gofmt -l . | grep -v '^web/node_modules/')" || (gofmt -l . ; exit 1)
	go vet ./...
	go run $(STATICCHECK) ./...

lint-web: ## ESLint and Prettier for the web app (after `make web`)
	cd web && npm run lint && npm run format:check

vuln: ## scan dependencies for known vulnerabilities
	go run $(GOVULNCHECK) ./...

check: lint test vuln ## everything CI runs on the Go side

# UPDATE_ROOT=path/to/root.json bundles the update trust anchor (from
# `skpanel-release root`); without it, installs from the tarball don't auto-update.
dist: web ## release tarballs for every architecture in dist/
	rm -rf dist && mkdir -p dist
	set -e; for arch in $(ARCHES); do \
		name=skpanel_$(VERSION)_linux_$$arch; dir=dist/$$name; \
		mkdir -p $$dir/systemd; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' -o $$dir/skpanel ./cmd/skpanel; \
		mkdir -p $$dir/motd $$dir/update; cp packaging/install.sh $$dir/; cp packaging/systemd/* $$dir/systemd/; cp packaging/motd/90-skpanel $$dir/motd/; \
		if [ -n "$(UPDATE_ROOT)" ]; then cp "$(UPDATE_ROOT)" $$dir/update/root.json; fi; \
		tar -C dist -czf dist/$$name.tar.gz $$name; rm -rf $$dir; \
	done
	cd dist && sha256sum *.tar.gz > SHA256SUMS

dev-agent: ## run the agent locally as the current user
	go run ./cmd/skpanel agent --dev --config packaging/dev.toml

dev-serve: ## run the API locally (pair with dev-agent and `npm run dev` in web/)
	go run ./cmd/skpanel serve --config packaging/dev.toml

clean:
	rm -rf bin dist web/dist/assets web/dist/index.html
