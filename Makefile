# Makefile — suite Casse. Compilation croisée depuis Linux (ARM64 ou x86_64)
# vers Windows, sans cgo. Builds reproductibles : -trimpath, -buildvcs=false,
# buildid vide, date = date du dernier commit.

SHELL       := /bin/bash
GO          ?= go
GOBIN       ?= $(shell $(GO) env GOPATH)/bin
GOLANGCI    ?= $(GOBIN)/golangci-lint
VERSION     ?= $(shell git describe --tags --match 'v*' --always --dirty 2>/dev/null | sed 's/^v//' || echo 0.0.0-dev)
COMMIT      ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo inconnu)
DATE        ?= $(shell git log -1 --format=%cI 2>/dev/null || echo inconnue)
ARCHS       ?= amd64 arm64
DIST        ?= dist
SIGN        ?= 0   # étape de signature : désactivée (voir docs/DEPLOIEMENT.md)

PKG_BI      := github.com/maxb1906/casse/pkg/buildinfo
LDFLAGS     := -s -w -buildid= -X $(PKG_BI).Version=$(VERSION) -X $(PKG_BI).Commit=$(COMMIT) -X $(PKG_BI).Date=$(DATE)
GOBUILD     := CGO_ENABLED=0 GOOS=windows $(GO) build -trimpath -buildvcs=false

# Disposition livrée (comme Établi et Géomètre) : casse.exe à la racine,
# les outils dans outils\.  dossier:cible (relative à windows-<arch>):tags
TOOLS := console:casse:desktop,production presse:outils/presse:desktop,production \
         trame:outils/trame:desktop,production mire:outils/mire:desktop,production feuillet:outils/feuillet:

.PHONY: all deps test lint vet windows release clean zeronet licenses ci winres

all: test lint windows

deps:
	$(GO) mod download
	@test -x $(GOLANGCI) || GOFLAGS= $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	@command -v wails >/dev/null || GOFLAGS= $(GO) install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
	@echo "mingw : inutile (aucun cgo)."

# third_party/ : code amont conservé tel quel (Windows uniquement, non analysé).
PKGS = $$($(GO) list ./... | grep -v /third_party/)

test:
	$(GO) test $(PKGS)

vet:
	$(GO) vet $(PKGS)
	GOOS=windows $(GO) vet $(PKGS)

# golangci-lint attend des dossiers (relatifs : le chemin du dépôt peut contenir des espaces).
LINTDIRS = $$($(GO) list -f '{{.Dir}}' ./... | grep -v /third_party/ | sed "s|^$$PWD|.|")

lint:
	$(GOLANGCI) run $(LINTDIRS)
	GOOS=windows $(GOLANGCI) run $(LINTDIRS)

# Contrôle « zéro réseau » de Feuillet (cadrage §5.4, CLAUDE.md).
zeronet:
	$(GO) run ./tools/zeronet

licenses:
	$(GO) run ./tools/licensecheck

winres:
	$(GO) run ./tools/winres -version $(VERSION)

windows: winres
	@set -e; for arch in $(ARCHS); do \
	  mkdir -p $(DIST)/windows-$$arch/outils; \
	  for t in $(TOOLS); do IFS=: read -r pkg name tags <<< "$$t"; \
	    if [ -d $$pkg/cmd ]; then \
	      echo "→ $$name.exe ($$arch)"; \
	      GOARCH=$$arch $(GOBUILD) -tags "$$tags" -ldflags "$(LDFLAGS) -H windowsgui" \
	        -o $(DIST)/windows-$$arch/$$name.exe ./$$pkg/cmd/*/ ; \
	    fi; \
	  done; \
	done
	$(GO) run ./tools/pecheck $(DIST)/windows-*/*.exe $(DIST)/windows-*/outils/*.exe

release: clean test vet zeronet licenses windows
	@set -e; cd $(DIST); for arch in $(ARCHS); do \
	  cp ../LICENSE windows-$$arch/LICENSE.txt; \
	  cp ../docs/DEPLOIEMENT.md ../THIRD_PARTY_LICENSES.md windows-$$arch/; done; \
	  find . -name '*.exe' -o -name '*.md' -o -name '*.txt' | LC_ALL=C sort | xargs sha256sum > SHA256SUMS
	@if [ "$(SIGN)" = "1" ]; then echo "signature : non configurée (voir docs/DEPLOIEMENT.md)"; exit 1; fi
	$(GO) run ./tools/pack -dist $(DIST) -version $(VERSION)
	@cat $(DIST)/SHA256SUMS

ci: vet test lint zeronet licenses windows

clean:
	rm -rf $(DIST)
