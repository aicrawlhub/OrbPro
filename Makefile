# StockPro: local development and testing.
#
#   make test        unit tests (with the race detector)
#   make cover       tests plus the 90% overall coverage gate
#   make scan        terminal scan on offline demo data (no internet, any hour)
#   make dev         desktop app with live reload on demo data
#   make run-demo    build the desktop app and open it on demo data
#   make build       production build for this OS
#
# Needs Go 1.24+ (go.mod pins the toolchain) and the Wails CLI:
#   go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.1
# Linux also needs: libgtk-3-dev libwebkit2gtk-4.1-dev (build with -tags webkit2_41)

GO        ?= go
WAILS     ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)
MIN_COVER ?= 90
VERSION   ?= 0.1.0-dev
LOCALHOME := $(CURDIR)/.localhome
PKG       := github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo
LDFLAGS   := -X $(PKG).Version=$(VERSION)

.PHONY: test cover scan dev run-demo build vet fmt

test:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...
	@test -z "$$(gofmt -l cmd internal main.go)" || (gofmt -l cmd internal main.go; echo "run: make fmt"; exit 1)

fmt:
	gofmt -w cmd internal main.go

cover:
	$(GO) test -race -coverprofile=coverage.out ./...
	@$(GO) tool cover -func=coverage.out | tail -1
	@$(GO) tool cover -func=coverage.out | tail -1 | awk -v min=$(MIN_COVER) '{gsub("%","",$$3); if ($$3+0 < min) {print "coverage " $$3 "% is below " min "%"; exit 1}}'

scan:
	$(GO) run ./cmd/stockpro-scan -data demo -swing

# Settings, journal and licence go to .localhome so your real profile is untouched.
dev:
	mkdir -p $(LOCALHOME)
	STOCKPRO_HOME=$(LOCALHOME) STOCKPRO_DATA=demo $(WAILS) dev -skipbindings

build:
	$(WAILS) build -clean -skipbindings -ldflags "$(LDFLAGS)"

run-demo: build
	mkdir -p $(LOCALHOME)
ifeq ($(shell uname),Darwin)
	open -n --env STOCKPRO_HOME=$(LOCALHOME) --env STOCKPRO_DATA=demo build/bin/StockPro.app
else
	STOCKPRO_HOME=$(LOCALHOME) ./build/bin/StockPro --demo
endif
