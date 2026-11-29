.PHONY: help demo up seed app stop clean test web-test \
        build tui tui-all tui-test tui-install native pyz install uninstall \
        dist dist-check rpm manifests docker \
        flagsmith flagsmith-down \
        desktop desktop-check desktop-install

VERSION := $(shell tr -d '[:space:]' < VERSION)
GO      ?= $(shell command -v go 2>/dev/null || echo $(HOME)/tools/go/bin/go)
CARGO   ?= $(shell command -v cargo 2>/dev/null || echo $(HOME)/.cargo/bin/cargo)
PREFIX  ?= $(HOME)/.local
DESTDIR ?=

# Statically linked, so the program has no glibc floor, and the version baked in.
GOFLAGS_REL = -trimpath -ldflags="-s -w -X main.version=$(VERSION)"

help:
	@echo "Install from source:"
	@echo "  make install              build everything and install under PREFIX ($(PREFIX))"
	@echo "  make install PREFIX=/usr DESTDIR=/tmp/pkgroot    what a distro package build uses"
	@echo "  make uninstall"
	@echo "Pieces:     make tui | native | pyz"
	@echo "Release:    make dist | dist-check | rpm | manifests | docker"
	@echo "Flagsmith:  make flagsmith     a real, persistent self-hosted Flagsmith on :8100"
	@echo "Demo:       make demo | up | seed | app | stop | clean"
	@echo "Test:       make test | tui-test"
	@echo "Other ways to install (script, packages, Homebrew, Docker): see INSTALL.md"

# ---- the demo stack (throwaway, demo-only credentials) -----------------------------------------
# The full walkthrough: stack, seed, shop, traffic, audit, gate.
demo:
	python3 demo/demo.py

# Just self-hosted Flagsmith on :8000.
up:
	docker compose up -d

# Create the admin and the experiments, then start the shop on :8080.
seed:
	python3 demo/seed.py

app:
	docker compose --profile app up -d --build demo

stop:
	docker compose --profile app down

clean:
	docker compose --profile app down -v

test:
	python3 -m pytest tests -q

# Browser-module tests: the local store, the vault, share links and signature
# parity with docket/attest.py. No browser or network needed.
web-test:
	node --test tests/web/store.test.mjs tests/web/attest.test.mjs

# ---- a real Flagsmith ------------------------------------------------------------------------------
flagsmith:
	python3 deploy/flagsmith/setup.py

flagsmith-down:
	python3 deploy/flagsmith/setup.py down

# ---- build and install from source ---------------------------------------------------------------
build: tui native pyz

tui:
	mkdir -p build
	cd tui && CGO_ENABLED=0 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui .

tui-all:
	mkdir -p build
	cd tui && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-linux-amd64 .
	cd tui && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-linux-arm64 .
	cd tui && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-darwin-arm64 .
	cd tui && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-darwin-amd64 .
	cd tui && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-windows-amd64.exe .
	cd tui && CGO_ENABLED=0 GOOS=windows GOARCH=arm64 $(GO) build $(GOFLAGS_REL) -o ../build/docket-tui-windows-arm64.exe .

tui-test:
	cd tui && $(GO) test ./...

# The native desktop app. Note the glibc it needs is the one of the machine that built it.
native:
	$(CARGO) build --release --locked --manifest-path desktop-native/Cargo.toml

pyz:
	mkdir -p build
	python3 scripts/release.py pyz --out build

install: build
	install -Dm755 build/docket_$(VERSION).pyz $(DESTDIR)$(PREFIX)/bin/docket
	install -Dm755 build/docket-tui $(DESTDIR)$(PREFIX)/bin/docket-tui
	install -Dm755 desktop-native/target/release/docket-desktop $(DESTDIR)$(PREFIX)/bin/docket-desktop
	sed 's|^Exec=.*|Exec=$(PREFIX)/bin/docket-desktop|' packaging/linux/in.langersword.Docket.desktop > build/in.langersword.Docket.desktop
	install -Dm644 build/in.langersword.Docket.desktop $(DESTDIR)$(PREFIX)/share/applications/in.langersword.Docket.desktop
	install -Dm644 desktop-native/assets/icon.png $(DESTDIR)$(PREFIX)/share/icons/hicolor/512x512/apps/in.langersword.Docket.png
	install -Dm644 LICENSE $(DESTDIR)$(PREFIX)/share/licenses/docket/LICENSE
	@echo "installed to $(DESTDIR)$(PREFIX). Check with: docket doctor"

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/docket $(DESTDIR)$(PREFIX)/bin/docket-tui $(DESTDIR)$(PREFIX)/bin/docket-desktop
	rm -f $(DESTDIR)$(PREFIX)/share/applications/in.langersword.Docket.desktop
	rm -f $(DESTDIR)$(PREFIX)/share/icons/hicolor/512x512/apps/in.langersword.Docket.png
	rm -rf $(DESTDIR)$(PREFIX)/share/licenses/docket

# Kept for people who only want the terminal UI.
tui-install: tui
	install -Dm755 build/docket-tui $(DESTDIR)$(PREFIX)/bin/docket-tui

# ---- release artifacts ---------------------------------------------------------------------------
# Everything this machine can make, into dist/release. CI makes the rest (see .github/workflows/release.yml).
dist:
	python3 scripts/release.py build

dist-check:
	python3 scripts/release.py verify dist/release

rpm:
	sh packaging/rpm/build.sh

# Homebrew, Scoop, winget and Arch manifests, filled from dist/release/SHA256SUMS.
manifests:
	python3 scripts/release.py render

docker:
	docker build -t docket:$(VERSION) -t docket:latest .

# ---- the old webview (Tauri) desktop shell: installs as docket-desktop-webview ------------------
desktop:
	cd desktop && npm install --no-audit --no-fund
	cd desktop && npm run build
	cd desktop && npm run tauri build -- --no-bundle

desktop-check:
	cd desktop && npm ci --no-audit --no-fund
	cd desktop && npm run build
	cd desktop/src-tauri && cargo check
	cd desktop/src-tauri && cargo test

desktop-install:
	./install-desktop.sh
