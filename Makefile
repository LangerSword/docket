.PHONY: demo up seed app stop clean test web-test tui tui-all tui-test tui-install desktop desktop-check desktop-install

GO ?= $(HOME)/tools/go/bin/go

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

tui:
	mkdir -p build
	cd tui && $(GO) build -trimpath -ldflags="-s -w" -o ../build/docket-tui .

tui-all:
	mkdir -p build
	cd tui && GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o ../build/docket-tui-linux-amd64 .
	cd tui && GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o ../build/docket-tui-darwin-arm64 .
	cd tui && GOOS=darwin GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o ../build/docket-tui-darwin-amd64 .
	cd tui && GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o ../build/docket-tui-windows-amd64.exe .

tui-test:
	cd tui && $(GO) test ./...

tui-install: tui
	install -Dm755 build/docket-tui $(HOME)/.local/bin/docket-tui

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
