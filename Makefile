.DEFAULT_GOAL := help

GO ?= go
NODE ?= node
NPM ?= npm
PYTHON ?= python3
PORT ?= 8080
PLAYWRIGHT_INSTALL_FLAGS ?=
BUILD_DIR := $(CURDIR)/.build
TOOLBIN := $(BUILD_DIR)/tools
WEB_DIR := $(BUILD_DIR)/web
EDITOR_WEB_DIR := $(BUILD_DIR)/leveleditor-web
EDITOR_PORT ?= 8081
TILE_MAKER_WEB_DIR := $(BUILD_DIR)/tilemaker-web
TILE_MAKER_PORT ?= 8082
SPRITE_EDITOR_WEB_DIR := $(BUILD_DIR)/spriteeditor-web
SPRITE_EDITOR_PORT ?= 8083
PIXEL_ART_WEB_DIR := $(BUILD_DIR)/pixelart-web
PIXEL_ART_PORT ?= 8084
SOUND_MAKER_WEB_DIR := $(BUILD_DIR)/soundmaker-web
SOUND_MAKER_PORT ?= 8085
FONT_EDITOR_WEB_DIR := $(BUILD_DIR)/fonteditor-web
FONT_EDITOR_PORT ?= 8086
PLAYWRIGHT_CACHE := $(BUILD_DIR)/playwright
PLAYGROUND := $(BUILD_DIR)/playground$(if $(filter windows,$(shell $(GO) env GOOS)),.exe)
BENCHMARK := $(BUILD_DIR)/playground-benchmark
BENCHMARK_WEB_DIR := $(BUILD_DIR)/benchmark-web
BENCHMARK_REPEATS ?= 3

include tools.mk

.PHONY: help doctor setup-tools fmt fmt-check lint test test-race test-wasm vuln docs-check relay-image check
help: ## List available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z][a-z-]*:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

doctor: ## Report the effective Go toolchain and module requirement
	@$(GO) list -m -f 'Go module minimum: {{.GoVersion}}'
	@$(GO) version

setup-tools: $(GOLANGCI) $(GOVULNCHECK) ## Install pinned Go developer tools

fmt: $(GOLANGCI) ## Format Go source in place
	"$(GOLANGCI)" fmt ./...

fmt-check: $(GOLANGCI) ## Check Go formatting without rewriting files
	"$(GOLANGCI)" fmt --diff ./...

lint: $(GOLANGCI) ## Run the Go lint policy in .golangci.yml
	"$(GOLANGCI)" run ./...

test: ## Run headless Go tests
	$(GO) test ./...

WASM_PACKAGES := ./art ./assets ./platform ./internal/platform/driver ./internal/atlas ./tile ./project ./internal/tilemaker ./engine/fixed ./engine/ode ./engine/rigid ./engine/ring ./engine/botrun ./engine/curve ./engine/autotile ./engine/view ./sprite/anim ./engine/rng ./engine/statefields ./engine/critter ./engine/flutter ./engine/gmath ./locale ./engine/effects ./engine/collide ./internal/collidebench ./engine/dynamics ./internal/dynamicsbench ./examples/skirmish ./examples/hero/arena ./examples/hero ./examples/hero/control ./internal/skirmishbench ./font ./ui ./ui/slots ./ui/toast ./ui/touchpad ./engine/daycycle ./engine/inventory ./engine/gfx ./engine/enginetest ./engine/flow ./engine/action ./engine/replay ./engine/desync ./engine/save ./engine ./engine/vision ./engine/lockstep ./engine/rollback ./engine/matchlog ./netlink/... ./audio ./audio/synth ./internal/sound ./internal/soundmaker ./level ./internal/leveleditor ./internal/fonteditor ./internal/pixelproject ./cmd/playground
WASM_TEST = GOOS=js GOARCH=wasm $(GO) test -exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec"

LINUX_AMD64_PACKAGES := ./engine/... ./examples/... ./level/... ./audio ./audio/synth ./art ./internal/collidebench ./internal/navbench ./internal/dynamicsbench
# The repository is mounted read-only; the caches live in the named volume goje-linux-amd64-cache.
# Packages that link the window or audio libraries need cgo and a display, so they are skipped and listed.
export LINUX_AMD64_SCRIPT := set -eu; \
	[ "$$(go env GOARCH)" = amd64 ] || { echo "not amd64: $$(go env GOARCH)" >&2; exit 1; }; \
	echo "running on $$(uname -m), GOARCH=$$(go env GOARCH), $$(go version)"; \
	go list -f '{{.ImportPath}} {{join .Deps " "}}' $(LINUX_AMD64_PACKAGES) > /tmp/deps; \
	grep -E 'go-gl|malgo' /tmp/deps | cut -d' ' -f1 | sed 's/^/skipped (needs cgo): /'; \
	pkgs=$$(grep -vE 'go-gl|malgo' /tmp/deps | cut -d' ' -f1); \
	go test -count=1 -timeout 40m $$pkgs

.PHONY: test-linux-amd64
test-linux-amd64: ## Run the packages that pin a hash on linux/amd64 in a container (needs Docker; slow when emulated)
	docker run --rm --platform linux/amd64 -v "$(CURDIR):/src:ro" -v goje-linux-amd64-cache:/cache -w /src \
		-e CGO_ENABLED=0 -e GOTOOLCHAIN=auto -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -e GOFLAGS=-buildvcs=false -e LINUX_AMD64_SCRIPT \
		golang:1.27 sh -c "$$LINUX_AMD64_SCRIPT"

test-wasm: ## Run the simulation tests as WebAssembly under Node
	$(WASM_TEST) $(WASM_PACKAGES)

test-race: ## Run Go tests with the native race detector
	$(GO) test -race ./...

vuln: $(GOVULNCHECK) ## Scan Go dependencies on the current target
	"$(GOVULNCHECK)" ./...

docs-check: ## Check local Markdown links, heading anchors, and tutorial snippets
	$(PYTHON) scripts/check-docs.py
	$(PYTHON) scripts/check-versions.py
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) -m unittest discover -s scripts
	$(PYTHON) scripts/check-tutorial.py

.PHONY: api-check
api-check: $(APIDIFF) ## Compare the Stable packages with the tag BASE (make api-check BASE=v0.1.0)
	APIDIFF="$(APIDIFF)" scripts/api-check.sh "$(BASE)"

relay-image: ## Build the relay container image goje-relay
	docker build -f deploy/relay/Dockerfile -t goje-relay .

check: fmt-check lint test docs-check ## Run the read-only quality gate

# The *-changed targets check only what changed since BASE; see CONTRIBUTING.md. $(call
# changed,SELECT,COMMAND) runs COMMAND with SELECT's output appended, or nothing if it is empty.
CHANGED := $(PYTHON) scripts/changed.py
changed = @selection=$$($(1)) && if [ -n "$$selection" ]; then set -x; $(2) $$selection; fi

.PHONY: fmt-changed fmt-check-changed lint-changed test-changed test-race-changed test-wasm-changed check-changed
fmt-changed: $(GOLANGCI) ## Format the Go files changed since BASE in place
	$(call changed,$(CHANGED) go-files,"$(GOLANGCI)" fmt)

fmt-check-changed: $(GOLANGCI) ## Check the formatting of the Go files changed since BASE
	$(call changed,$(CHANGED) go-files,"$(GOLANGCI)" fmt --diff)

lint-changed: $(GOLANGCI) ## Lint the packages that changes since BASE affect
	$(call changed,$(CHANGED) packages,"$(GOLANGCI)" run)

test-changed: ## Run headless Go tests of the packages that changes since BASE affect
	$(call changed,$(CHANGED) packages,$(GO) test)

test-race-changed: ## Run race-detector tests of the packages that changes since BASE affect
	$(call changed,$(CHANGED) packages,$(GO) test -race)

test-wasm-changed: ## Run the WebAssembly tests of the packages that changes since BASE affect
	$(call changed,GOOS=js GOARCH=wasm $(CHANGED) packages $(WASM_PACKAGES),$(WASM_TEST))

check-changed: fmt-check-changed lint-changed test-changed ## Run the quality gate on changes since BASE
	@files=$$($(CHANGED) files) && if [ -n "$$files" ]; then set -x; $(PYTHON) scripts/check-docs.py; fi

.PHONY: build-desktop run-desktop smoke-desktop build-web serve-web setup-web smoke-web check-example
build-desktop: ## Build the native playground
	mkdir -p "$(BUILD_DIR)"
	$(GO) build -o "$(PLAYGROUND)" ./cmd/playground

run-desktop: build-desktop ## Open the native playground window
	"$(PLAYGROUND)"

smoke-desktop: ## Check all playground fixtures in native windows
	mkdir -p "$(BUILD_DIR)"
	$(GO) build -tags goje_smoke -o "$(BUILD_DIR)/playground-smoke" ./cmd/playground
	for scenario in --pickup --courtyard --authored --yard --terrace --crowd --skirmish --outpost --image; do \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$(BUILD_DIR)/playground-smoke" $$scenario || exit 1; \
	done

build-web: ## Build the playground Wasm and browser files
	mkdir -p "$(WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(WEB_DIR)/playground.wasm" ./cmd/playground
	install -m 0644 web/playground/index.html web/playground/system.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(WEB_DIR)/"

serve-web: build-web ## Serve the playground on loopback (PORT=8080 by default)
	$(NODE) scripts/playground-server.mjs "$(PORT)"

setup-web: ## Install pinned browser smoke dependencies and Chromium
	$(NPM) ci
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NPM) exec -- playwright install --only-shell $(PLAYWRIGHT_INSTALL_FLAGS) chromium

smoke-web: build-web ## Drive the Wasm playground in Chromium and check canvas pixels
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-web.mjs

.PHONY: smoke-font-atlas
smoke-font-atlas: ## Check in Chromium that transparent cells of a packed image stay clear at fractional canvas scales
	GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-font-atlas.mjs

.PHONY: smoke-pixels
smoke-pixels: ## Compare rotated, scaled, and mirrored images, backdrops, effects, and blended clips with a software reference in the browser and natively
	@set -eu; mkdir -p "$(BUILD_DIR)"; tmp=$$(mktemp -d "$(BUILD_DIR)/pixels.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		$(GO) build -tags goje_smoke -o "$$tmp/pixelsmoke" ./internal/platform/pixelsmoke; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=60)' "$$tmp/pixelsmoke"; \
		GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-pixels.mjs

.PHONY: setup-browsers smoke-browsers
setup-browsers: ## Install Firefox and WebKit into the Playwright cache, after make setup-web
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NPM) exec -- playwright install $(PLAYWRIGHT_INSTALL_FLAGS) firefox webkit

# BROWSER selects the browser of smoke-web, smoke-font-atlas, smoke-pixels, smoke-input, smoke-hero, and smoke-pwa; a check that a browser cannot do is skipped with its name printed.
smoke-browsers: build-web ## Run the web, input, Hero, and offline web app smokes in Firefox and WebKit (needs make setup-browsers)
	@tmp=$$(mktemp -d "$(BUILD_DIR)/browsers.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		$(GO) build -o "$$tmp/goje" ./cmd/goje; \
		$$tmp/goje build -o "$$tmp/app" -name hero -target web ./examples/hero; \
		$$tmp/goje build -o "$$tmp/next" -name hero-next -target web ./examples/hero; \
		for browser in firefox webkit; do \
			export BROWSER=$$browser PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)"; \
			$(NODE) scripts/smoke-web.mjs || exit 1; \
			$(NODE) scripts/smoke-font-atlas.mjs || exit 1; \
			$(NODE) scripts/smoke-pixels.mjs || exit 1; \
			$(NODE) scripts/smoke-input.mjs || exit 1; \
			$(NODE) scripts/smoke-pwa.mjs "$$tmp/app/web" "$$tmp/next/web" || exit 1; \
			scripts/smoke-hero.sh || exit 1; \
		done

.PHONY: build-level-editor serve-level-editor smoke-level-editor smoke-level-roundtrip
build-level-editor: ## Build the standalone browser Level Builder
	mkdir -p "$(EDITOR_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(EDITOR_WEB_DIR)/editor.wasm" ./cmd/leveleditor
	install -m 0644 web/leveleditor/index.html web/leveleditor/editor.mjs web/leveleditor/editor.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(EDITOR_WEB_DIR)/"

serve-level-editor: build-level-editor ## Serve the Level Builder on loopback (EDITOR_PORT=8081 by default)
	$(NODE) scripts/level-editor-server.mjs "$(EDITOR_PORT)"

smoke-level-editor: build-level-editor ## Verify editing and download in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-level-editor.mjs

.PHONY: smoke-placement-editor
smoke-placement-editor: build-level-editor ## Add, change, and delete placements in the Level Builder in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-placement-editor.mjs

.PHONY: smoke-level-ground smoke-level-layers smoke-level-prefabs smoke-level-props
smoke-level-ground: build-level-editor ## Draw, edit, and delete ground surfaces in the Level Builder and compare the exact export
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-level-v4.mjs ground

smoke-level-layers: build-level-editor ## Add, hide, rename, and remove layers in the Level Builder and compare the exact export
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-level-v4.mjs layers

smoke-level-prefabs: build-level-editor ## Capture a prefab, download the library, and stamp it into another level in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-level-v4.mjs prefabs

smoke-level-props: build-level-editor ## Open a version 6 level with placement props, edit it, and compare the exact export in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-level-v4.mjs props

.PHONY: smoke-versus-editor
smoke-versus-editor: build-level-editor ## Reauthor the versus level in Chromium and compare the exact export
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/versus-editor.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-versus-editor.mjs "$$tmp/versus.json"

.PHONY: build-tile-maker serve-tile-maker smoke-tile-maker
build-tile-maker: ## Build the standalone browser Tile Maker
	mkdir -p "$(TILE_MAKER_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(TILE_MAKER_WEB_DIR)/tilemaker.wasm" ./cmd/tilemaker
	install -m 0644 web/tilemaker/index.html web/tilemaker/tilemaker.mjs web/tilemaker/tilemaker.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(TILE_MAKER_WEB_DIR)/"

serve-tile-maker: build-tile-maker ## Serve the Tile Maker on loopback (TILE_MAKER_PORT=8082 by default)
	$(NODE) scripts/tile-maker-server.mjs "$(TILE_MAKER_PORT)"

smoke-tile-maker: build-tile-maker ## Verify pixel editing, previews, and PNG handoff in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-tile-maker.mjs

.PHONY: build-pixel-art serve-pixel-art smoke-pixel-art
build-pixel-art: ## Build the standalone browser Pixel Art Maker
	mkdir -p "$(PIXEL_ART_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(PIXEL_ART_WEB_DIR)/pixelart.wasm" ./cmd/pixelart
	install -m 0644 web/pixelart/index.html web/pixelart/editor.mjs web/pixelart/editor.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(PIXEL_ART_WEB_DIR)/"

serve-pixel-art: build-pixel-art ## Serve the Pixel Art Maker on loopback (PIXEL_ART_PORT=8084 by default)
	$(NODE) scripts/pixel-art-server.mjs "$(PIXEL_ART_PORT)"

smoke-pixel-art: build-pixel-art ## Verify layers, timeline, palette, playback, project files, and sheet export in Chromium
	GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-pixel-art.mjs

.PHONY: build-sound-maker serve-sound-maker smoke-sound-maker
build-sound-maker: ## Build the standalone browser Sound Maker
	mkdir -p "$(SOUND_MAKER_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(SOUND_MAKER_WEB_DIR)/soundmaker.wasm" ./cmd/soundmaker
	install -m 0644 web/soundmaker/index.html web/soundmaker/editor.mjs web/soundmaker/editor.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(SOUND_MAKER_WEB_DIR)/"

serve-sound-maker: build-sound-maker ## Serve the Sound Maker on loopback (SOUND_MAKER_PORT=8085 by default)
	$(NODE) scripts/sound-maker-server.mjs "$(SOUND_MAKER_PORT)"

smoke-sound-maker: build-sound-maker ## Edit, preview, and export effects and music in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-sound-maker.mjs

.PHONY: build-font-editor serve-font-editor smoke-font-editor
build-font-editor: ## Build the standalone browser Font Editor
	mkdir -p "$(FONT_EDITOR_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(FONT_EDITOR_WEB_DIR)/fonteditor.wasm" ./cmd/fonteditor
	install -m 0644 web/fonteditor/index.html web/fonteditor/editor.mjs web/fonteditor/editor.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(FONT_EDITOR_WEB_DIR)/"

serve-font-editor: build-font-editor ## Serve the Font Editor on loopback (FONT_EDITOR_PORT=8086 by default)
	$(NODE) scripts/font-editor-server.mjs "$(FONT_EDITOR_PORT)"

smoke-font-editor: build-font-editor ## Edit a glyph in Chromium and check the export with fontcheck and font.Decode
	GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-font-editor.mjs

.PHONY: build-sprite-editor serve-sprite-editor smoke-sprite-editor smoke-sprite-clip-events smoke-sprite-roundtrip smoke-sprite-roundtrip-clips smoke-pixel-art-roundtrip
build-sprite-editor: ## Build the standalone browser Sprite Clip Editor
	mkdir -p "$(SPRITE_EDITOR_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -o "$(SPRITE_EDITOR_WEB_DIR)/spriteeditor.wasm" ./cmd/spriteeditor
	install -m 0644 web/spriteeditor/index.html web/spriteeditor/editor.mjs web/spriteeditor/editor.css \
		"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(SPRITE_EDITOR_WEB_DIR)/"

serve-sprite-editor: build-sprite-editor ## Serve the Sprite Clip Editor on loopback (SPRITE_EDITOR_PORT=8083 by default)
	$(NODE) scripts/sprite-editor-server.mjs "$(SPRITE_EDITOR_PORT)"

smoke-sprite-editor: build-sprite-editor ## Verify clip editing, playback, and JSON handoff in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-sprite-editor.mjs

smoke-sprite-clip-events: build-sprite-editor ## Verify event and hitbox editing, history, and the validated download in Chromium
	GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-sprite-clip-events.mjs

# One scratch round trip: $(1) writes tomato.png and tomato.json into "$$tmp", and then both games play them.
define sprite_roundtrip
set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/sprite-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/courtyard/web" "$$tmp/beacon/web"; \
		$(1) "$$tmp"; \
		png="$$tmp/tomato.png"; \
		$(GO) run ./cmd/spritecheck "$$png" "$$tmp/tomato.json"; \
		cp cmd/playground/*.go cmd/playground/goje.json cmd/playground/outpost_music.json "$$tmp/courtyard/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/courtyard/"; \
		cp examples/beacon/*.go "$$tmp/beacon/"; \
		cp -R examples/beacon/assets "$$tmp/beacon/"; \
		for assets in "$$tmp/courtyard/art" "$$tmp/beacon/assets"; do \
			cp "$$png" "$$tmp/tomato.json" "$$assets/"; \
		done; \
		$(GO) build -tags goje_smoke -o "$$tmp/courtyard-smoke" "$$tmp/courtyard"; \
		$(GO) build -tags goje_smoke,goje_beacon_smoke -o "$$tmp/beacon-smoke" "$$tmp/beacon"; \
		wasm_exec="$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/courtyard/web/playground.wasm" "$$tmp/courtyard"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/beacon/web/playground.wasm" "$$tmp/beacon"; \
		install -m 0644 web/playground/index.html "$$wasm_exec" "$$tmp/courtyard/web/"; \
		install -m 0644 examples/beacon/web/index.html "$$wasm_exec" "$$tmp/beacon/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/courtyard-smoke" --sprite; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/beacon-smoke" --sprite; \
		$(NODE) scripts/smoke-web.mjs --sprite "$$tmp/courtyard/web"; \
		$(NODE) scripts/smoke-beacon.mjs sprite "$$tmp/beacon/web"
endef

smoke-sprite-roundtrip: smoke-sprite-roundtrip-clips smoke-pixel-art-roundtrip ## Paint, animate, and play both editor paths on desktop and web

smoke-sprite-roundtrip-clips: build-pixel-art build-sprite-editor ## Paint in the Pixel Art Maker, animate in the Sprite Clip Editor, and play both downloads
	@$(call sprite_roundtrip,$(NODE) scripts/smoke-sprite-editor.mjs)

smoke-pixel-art-roundtrip: build-pixel-art ## Author clips in the Pixel Art Maker alone and play its sheet and JSON
	@$(call sprite_roundtrip,$(NODE) scripts/smoke-pixel-art-sheet.mjs)

smoke-level-roundtrip: build-level-editor build-tile-maker ## Play both browser exports on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/level-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/playground" "$$tmp/web"; \
		cp cmd/playground/*.go cmd/playground/outpost_music.json "$$tmp/playground/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/playground/"; \
		printf '%s\n' '{"version":1,"level":"levels/edited.json","ground":"art/edited.png"}' > "$$tmp/playground/goje.json"; \
		tile="$$tmp/playground/art/edited.png"; \
		$(NODE) scripts/smoke-tile-maker.mjs "$$tile"; \
		$(GO) run ./cmd/tilecheck "$$tile"; \
		level="$$tmp/playground/levels/edited.json"; \
		$(NODE) scripts/smoke-level-editor.mjs "$$level"; \
		$(GO) run ./cmd/levelcheck -courtyard "$$level"; \
		$(GO) run ./cmd/projectcheck "$$tmp/playground"; \
		$(GO) build -tags goje_smoke -o "$$tmp/playground-smoke" "$$tmp/playground"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/web/playground.wasm" "$$tmp/playground"; \
		install -m 0644 web/playground/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/playground-smoke" --shortcut; \
		$(NODE) scripts/smoke-web.mjs "$$tmp/web"

.PHONY: smoke-tileset-roundtrip
smoke-tileset-roundtrip: build-tile-maker ## Draw the playground's ground from a downloaded tile set on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/tileset-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/playground" "$$tmp/web"; \
		cp cmd/playground/*.go cmd/playground/goje.json cmd/playground/outpost_music.json "$$tmp/playground/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/playground/"; \
		set="$$tmp/playground/art/set.png"; \
		$(NODE) scripts/smoke-tile-maker.mjs "$$tmp/tile.png" "$$set"; \
		printf '%s\n' '{"version":2,"level":"levels/courtyard.json","ground":"art/ground.png","autotile":"art/set.png"}' > "$$tmp/playground/goje.json"; \
		$(GO) run ./cmd/projectcheck "$$tmp/playground" | tee "$$tmp/check.txt"; \
		grep -q ', autotile set)' "$$tmp/check.txt"; \
		$(GO) build -tags goje_smoke -o "$$tmp/playground-smoke" "$$tmp/playground"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/web/playground.wasm" "$$tmp/playground"; \
		install -m 0644 web/playground/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/playground-smoke" --autotile; \
		$(NODE) scripts/smoke-web.mjs --autotile "$$tmp/web" "$$set"

.PHONY: smoke-zone-roundtrip
smoke-zone-roundtrip: build-level-editor ## Author the yard's zones in the Level Builder and play them on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/zone-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/playground" "$$tmp/web"; \
		cp cmd/playground/*.go cmd/playground/goje.json cmd/playground/outpost_music.json "$$tmp/playground/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/playground/"; \
		level="$$tmp/playground/levels/yard.json"; \
		rm "$$level"; \
		$(NODE) scripts/smoke-zone-editor.mjs "$$level"; \
		$(GO) run ./cmd/levelcheck -courtyard "$$level"; \
		$(GO) build -tags goje_smoke -o "$$tmp/playground-smoke" "$$tmp/playground"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/web/playground.wasm" "$$tmp/playground"; \
		install -m 0644 web/playground/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/playground-smoke" --yard; \
		$(NODE) scripts/smoke-web.mjs --yard "$$tmp/web"

.PHONY: smoke-terrace-roundtrip
smoke-terrace-roundtrip: build-level-editor ## Author the terrace in the Level Builder and play the export on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/terrace-author.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-terrace-author.mjs "$$tmp/terrace.json"; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)" \
			scripts/roundtrip-m45.sh "$$tmp/terrace.json"

.PHONY: smoke-outpost-roundtrip
smoke-outpost-roundtrip: build-level-editor ## Author the outpost's placements and zones in the Level Builder and play them on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/outpost-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/playground" "$$tmp/web"; \
		cp cmd/playground/*.go cmd/playground/goje.json cmd/playground/outpost_music.json "$$tmp/playground/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/playground/"; \
		level="$$tmp/playground/levels/outpost.json"; \
		rm "$$level"; \
		$(NODE) scripts/smoke-outpost-editor.mjs "$$level"; \
		$(GO) build -tags goje_smoke -o "$$tmp/playground-smoke" "$$tmp/playground"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/web/playground.wasm" "$$tmp/playground"; \
		install -m 0644 web/playground/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$$tmp/playground-smoke" --outpost; \
		$(NODE) scripts/smoke-web.mjs --outpost "$$tmp/web"

.PHONY: smoke-beacon
smoke-beacon: build-level-editor build-tile-maker ## Author and play an independent 2D game on desktop and web
	@set -eu; tmp=$$(mktemp -d "$(BUILD_DIR)/beacon.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GOWORK=off; \
		mkdir -p "$$tmp/assets" "$$tmp/web"; \
		cp examples/beacon/*.go "$$tmp/"; \
		cp examples/beacon/assets/goje.json "$$tmp/assets/"; \
		for asset in tomato.png tomato.json; do \
			cmp "sprite/testdata/$$asset" "cmd/playground/art/$$asset"; \
			cmp "sprite/testdata/$$asset" "examples/beacon/assets/$$asset"; \
		done; \
		cp examples/beacon/assets/tomato.png examples/beacon/assets/tomato.json "$$tmp/assets/"; \
		cp examples/beacon/assets/toggle.wav examples/beacon/assets/music.flac "$$tmp/assets/"; \
		$(NODE) scripts/smoke-beacon.mjs author "$$tmp/assets"; \
		$(GO) run ./cmd/projectcheck "$$tmp/assets"; \
		go_version=$$($(GO) list -m -f '{{.GoVersion}}'); \
		$(GO) build -tags goje_smoke,goje_beacon_smoke -o "$$tmp/beacon-smoke" "$$tmp"; \
		rm "$$tmp/run_smoke.go" "$$tmp/run_bench.go"; \
		cd "$$tmp"; \
		$(GO) mod init example.com/beacon; \
		$(GO) mod edit -go="$$go_version" \
			-require=github.com/krapht-foundation/goje@v0.0.0 \
			-replace=github.com/krapht-foundation/goje="$(CURDIR)"; \
		$(GO) mod tidy; \
		$(GO) build .; \
		GOOS=js GOARCH=wasm $(GO) build -o web/playground.wasm .; \
		install -m 0644 "$(CURDIR)/examples/beacon/web/index.html" \
			"$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" web/; \
		$(PYTHON) -c 'import subprocess; subprocess.run(["./beacon-smoke"], check=True, timeout=20)'; \
		$(NODE) "$(CURDIR)/scripts/smoke-beacon.mjs" play "$$tmp/web"

.PHONY: smoke-beacon-audio
smoke-beacon-audio: ## Verify Beacon PCM output on desktop and in Chromium
	@set -eu; mkdir -p "$(BUILD_DIR)"; \
		tmp=$$(mktemp -d "$(BUILD_DIR)/beacon-audio.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		$(GO) build -tags goje_smoke,goje_beacon_smoke -o "$$tmp/beacon" ./examples/beacon; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/playground.wasm" ./examples/beacon; \
		install -m 0644 examples/beacon/web/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run([sys.argv[1], "--audio"], check=True, timeout=10)' "$$tmp/beacon"; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-beacon-audio.mjs "$$tmp"

.PHONY: smoke-input
smoke-input: build-web ## Drive the input probe with touch and a fake gamepad in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-input.mjs

.PHONY: smoke-system run-syscheck
smoke-system: build-web ## Drive the web system report page with a fake gamepad, touch, and keys (BROWSER selects the browser)
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-system.mjs

run-syscheck: ## Write the desktop system report to goje-system-desktop.json (SECONDS=20)
	$(GO) run ./cmd/syscheck -seconds "$(or $(SECONDS),20)"

.PHONY: smoke-mixer
smoke-mixer: ## Compare overlapping cues and looping music in the Go mixer and the Web Audio graph
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-mixer.mjs

.PHONY: smoke-goje-build
smoke-goje-build: build-level-editor build-tile-maker ## Build and package Beacon with cmd/goje and play both outputs
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)" scripts/smoke-goje-build.sh

.PHONY: smoke-hero
smoke-hero: ## Build and package Hero with cmd/goje, play the desktop and web outputs, and check the release files
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)" scripts/smoke-hero.sh

.PHONY: smoke-hero-audio
smoke-hero-audio: ## Compare Hero's audio with the Go mixer's output on desktop and in Chromium
	@set -eu; mkdir -p "$(BUILD_DIR)"; tmp=$$(mktemp -d "$(BUILD_DIR)/hero-audio.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		$(GO) build -o "$$tmp/goje" ./cmd/goje; \
		$(GO) build -tags goje_hero_smoke,goje_smoke -o "$$tmp/hero" ./examples/hero; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run([sys.argv[1], "--audio"], check=True, timeout=40)' "$$tmp/hero"; \
		"$$tmp/goje" build -o "$$tmp/auto" -name hero -tags goje_hero_smoke -target web ./examples/hero; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-hero-audio.mjs "$$tmp/auto/web"

.PHONY: gallery
gallery: build-web build-level-editor build-tile-maker build-pixel-art build-sprite-editor build-sound-maker build-font-editor ## Write the screenshots of docs/gallery.md to docs/images with Chromium
	GO="$(GO)" PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/gallery.mjs

.PHONY: smoke-hot-reload
smoke-hot-reload: ## Edit Hero's assets while it runs on desktop and in Chromium, and check that the running game follows
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)" scripts/smoke-hot-reload.sh

.PHONY: smoke-hero-clip-roundtrip
smoke-hero-clip-roundtrip: build-sprite-editor ## Re-author Hero's swing hitbox and step event in the Sprite Clip Editor, and play the export on desktop and web
	@set -eu; mkdir -p "$(BUILD_DIR)"; tmp=$$(mktemp -d "$(BUILD_DIR)/hero-clips.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		mkdir -p "$$tmp/hero"; \
		for f in examples/hero/*.go; do case "$$f" in *_test.go) ;; *) cp "$$f" "$$tmp/hero/" ;; esac; done; \
		cp -R examples/hero/arena examples/hero/control examples/hero/assets "$$tmp/hero/"; \
		find "$$tmp/hero" -name '*_test.go' -delete; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/smoke-hero-clip-roundtrip.mjs examples/hero/assets "$$tmp/hero/assets/hero.json"; \
		$(GO) run ./cmd/goje assets "$$tmp/hero/assets" > /dev/null; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" PYTHON="$(PYTHON)" HERO_DIR="$$tmp/hero" scripts/smoke-hero.sh

.PHONY: smoke-goje-new
smoke-goje-new: ## Create a game with goje new, build it for the web, and play it in Chromium
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" scripts/smoke-goje-new.sh

.PHONY: smoke-tool
smoke-tool: ## Play the web builds of a new game and the top-down template with cmd/smoke in an installed Chromium-family browser
	GO="$(GO)" scripts/smoke-tool.sh

.PHONY: smoke-goje-new-desktop
smoke-goje-new-desktop: ## Create a game with goje new, build it for the desktop, and present frames in a native window
	GO="$(GO)" PYTHON="$(PYTHON)" scripts/smoke-goje-new-desktop.sh

.PHONY: smoke-tutorial
smoke-tutorial: ## Play the tutorial's last step in Chromium, then package it and check the signed manifest
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" NODE="$(NODE)" scripts/smoke-tutorial.sh

.PHONY: test-installers-deb test-installers-macos
test-installers-deb: ## Build beacon's .deb on linux/amd64 and install, remove, and purge it in Debian (needs Docker; slow when emulated)
	scripts/test-installers.sh deb

test-installers-macos: ## Build beacon's disk image, mount it, and run scripts/sign/macos.sh (macOS only)
	scripts/test-installers.sh macos

.PHONY: smoke-ws smoke-online benchmark-lockstep
smoke-ws: ## Check the relay and the WebSocket subset against Chromium's own WebSocket
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-ws.mjs

smoke-online: build-web ## Play co-op and versus, inject a divergence and a state fault, and verify live watch, rejoin, and replays
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-online.mjs
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-online.mjs --fault
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-online.mjs --state-fault
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" GO="$(GO)" $(NODE) scripts/smoke-online.mjs --versus --live

benchmark-lockstep: ## Measure one lockstep tick for two players natively and as WebAssembly under Node
	$(GO) test -run '^$$' -bench . -benchmem ./engine/lockstep
	GOOS=js GOARCH=wasm $(GO) test -run '^$$' -bench . -benchmem \
		-exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./engine/lockstep

.PHONY: benchmark-mixer
benchmark-mixer: ## Measure sound and music mixing per 512-frame buffer natively and as WebAssembly under Node
	$(GO) test -run '^$$' -bench 'MixerRender|MixerMusic|Queue' -benchmem ./audio ./internal/sound
	GOOS=js GOARCH=wasm $(GO) test -run '^$$' -bench 'MixerRender|MixerMusic|Queue' -benchmem \
		-exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./audio ./internal/sound

.PHONY: smoke-sound-roundtrip
smoke-sound-roundtrip: build-sound-maker ## Make a sound in the Sound Maker, then play that download in Beacon on desktop and web
	@set -eu; mkdir -p "$(BUILD_DIR)"; \
		tmp=$$(mktemp -d "$(BUILD_DIR)/sound-roundtrip.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		export PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)"; \
		mkdir -p "$$tmp/beacon/web"; \
		$(NODE) scripts/smoke-sound-maker.mjs "$$tmp/toggle.wav"; \
		if cmp -s "$$tmp/toggle.wav" examples/beacon/assets/toggle.wav; then echo 'the export must differ from the shipped cue' >&2; exit 1; fi; \
		cp examples/beacon/*.go "$$tmp/beacon/"; \
		cp -R examples/beacon/assets "$$tmp/beacon/"; \
		cp "$$tmp/toggle.wav" "$$tmp/beacon/assets/toggle.wav"; \
		$(GO) build -tags goje_smoke,goje_beacon_smoke -o "$$tmp/beacon-smoke" "$$tmp/beacon"; \
		GOOS=js GOARCH=wasm $(GO) build -o "$$tmp/beacon/web/playground.wasm" "$$tmp/beacon"; \
		install -m 0644 examples/beacon/web/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/beacon/web/"; \
		$(PYTHON) -c 'import subprocess, sys; subprocess.run([sys.argv[1], "--audio"], check=True, timeout=10)' "$$tmp/beacon-smoke"; \
		$(NODE) scripts/smoke-beacon-audio.mjs "$$tmp/beacon/web" "$$tmp/toggle.wav"

.PHONY: benchmark-beacon-audio
benchmark-beacon-audio: ## Compare audio off, idle, and burst modes on desktop and in Chromium
	@set -eu; mkdir -p "$(BUILD_DIR)"; \
		tmp=$$(mktemp -d "$(BUILD_DIR)/beacon-audio-bench.XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
		$(GO) build -tags goje_bench -o "$$tmp/beacon" ./examples/beacon; \
		GOOS=js GOARCH=wasm $(GO) build -tags goje_bench -o "$$tmp/playground.wasm" ./examples/beacon; \
		install -m 0644 examples/beacon/web/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/"; \
		i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do \
			if [ $$((i % 2)) -eq 0 ]; then modes='off idle burst'; else modes='burst idle off'; fi; \
			for mode in $$modes; do GOJE_BENCH_MODE=$$mode "$$tmp/beacon"; done; \
			i=$$((i + 1)); \
		done; \
		PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-web.mjs "$$tmp" "$(BENCHMARK_REPEATS)" beacon

check-example: ## Build the reference playground from a separate module on desktop and web
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
		cp cmd/playground/main.go cmd/playground/game.go cmd/playground/courtyard.go "$$tmp/"; \
		cp cmd/playground/authored.go cmd/playground/yard.go cmd/playground/skirmish.go cmd/playground/goje.json "$$tmp/"; \
		cp cmd/playground/outpost.go cmd/playground/outpost_app.go cmd/playground/outpost_session.go "$$tmp/"; \
		cp cmd/playground/outpost_controls.go cmd/playground/outpost_sounds.go cmd/playground/inputprobe.go "$$tmp/"; \
		cp cmd/playground/outpost_online.go cmd/playground/outpost_online_app.go cmd/playground/outpost_match_watch.go "$$tmp/"; \
		cp cmd/playground/outpost_live_watch.go cmd/playground/outpost_online_proof.go cmd/playground/outpost_rejoin.go "$$tmp/"; \
		cp cmd/playground/outpost_online_config.go cmd/playground/outpost_online_config_js.go "$$tmp/"; \
		cp cmd/playground/terrace.go cmd/playground/outpost_desync.go "$$tmp/"; \
		printf '%s\n' 'package main' '' 'import "github.com/krapht-foundation/goje/engine"' '' \
			'// The crowd scene drives the internal navigation benchmark, which a separate module cannot import.' \
			'func newCrowdScene() engine.Scene { return nil }' > "$$tmp/crowd.go"; \
		cp cmd/playground/outpost_report_js.go cmd/playground/outpost_report_native.go "$$tmp/"; \
		cp cmd/playground/outpost_music.json "$$tmp/"; \
		cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$$tmp/"; \
		go_version=$$($(GO) list -m -f '{{.GoVersion}}'); \
		cd "$$tmp"; export GOWORK=off; \
		$(GO) mod init example.com/playground; \
		$(GO) mod edit -go="$$go_version" \
			-require=github.com/krapht-foundation/goje@v0.0.0 \
			-replace=github.com/krapht-foundation/goje="$(CURDIR)"; \
		$(GO) mod tidy; \
		$(GO) build .; \
		GOOS=js GOARCH=wasm $(GO) build -o playground.wasm .; \
		echo "External reference builds passed: desktop and Wasm"

.PHONY: benchmark-desktop benchmark-web
BENCHMARK_FIXTURE ?= pickup
BENCHMARK_DENSE := $(if $(filter ground,$(BENCHMARK_FIXTURE)),16384,2048)

benchmark-desktop: ## Compare the selected playground workload on desktop
	mkdir -p "$(BUILD_DIR)"
	$(GO) build -tags goje_bench -o "$(BENCHMARK)" ./cmd/playground
	@set -eu; for sprites in 0 $(BENCHMARK_DENSE); do \
		i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do \
			if [ $$((i % 2)) -eq 0 ]; then modes='off on'; else modes='on off'; fi; \
			for mode in $$modes; do \
				GOJE_BENCH_MODE=$$mode GOJE_BENCH_SPRITES=$$sprites GOJE_BENCH_FIXTURE="$(BENCHMARK_FIXTURE)" "$(BENCHMARK)"; \
			done; \
			i=$$((i + 1)); \
		done; \
	done

benchmark-web: ## Compare the selected playground workload in Chromium
	mkdir -p "$(BENCHMARK_WEB_DIR)"
	GOOS=js GOARCH=wasm $(GO) build -tags goje_bench -o "$(BENCHMARK_WEB_DIR)/playground.wasm" ./cmd/playground
	install -m 0644 web/playground/index.html "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(BENCHMARK_WEB_DIR)/"
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-web.mjs "$(BENCHMARK_WEB_DIR)" "$(BENCHMARK_REPEATS)" "$(BENCHMARK_FIXTURE)"

.PHONY: benchmark-collide
benchmark-collide: ## Measure collision with 2,048 bodies natively and in Chromium
	$(GO) build -o "$(BUILD_DIR)/collidebench" ./cmd/collidebench
	i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do "$(BUILD_DIR)/collidebench"; i=$$((i + 1)); done
	mkdir -p "$(BUILD_DIR)/collide-web"
	GOOS=js GOARCH=wasm $(GO) build -o "$(BUILD_DIR)/collide-web/collidebench.wasm" ./cmd/collidebench
	install -m 0644 "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(BUILD_DIR)/collide-web/"
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-collide.mjs "$(BUILD_DIR)/collide-web" "$(BENCHMARK_REPEATS)"

.PHONY: benchmark-dynamics
benchmark-dynamics: ## Measure dynamics with 2,048 bodies natively, in Node as WebAssembly, and in Chromium
	$(GO) build -o "$(BUILD_DIR)/dynamicsbench" ./cmd/dynamicsbench
	i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do "$(BUILD_DIR)/dynamicsbench"; i=$$((i + 1)); done
	GOOS=js GOARCH=wasm $(GO) build -o "$(BUILD_DIR)/dynamicsbench.wasm" ./cmd/dynamicsbench
	GOOS=js GOARCH=wasm $(GO) run -exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/dynamicsbench
	mkdir -p "$(BUILD_DIR)/dynamics-web"
	cp "$(BUILD_DIR)/dynamicsbench.wasm" "$(BUILD_DIR)/dynamics-web/"
	install -m 0644 "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(BUILD_DIR)/dynamics-web/"
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-collide.mjs "$(BUILD_DIR)/dynamics-web" "$(BENCHMARK_REPEATS)" dynamicsbench

.PHONY: benchmark-navigation
benchmark-navigation: ## Measure a field build and a 1,024-agent crowd natively, in Node as WebAssembly, and in Chromium
	$(GO) build -o "$(BUILD_DIR)/navbench" ./cmd/navbench
	i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do "$(BUILD_DIR)/navbench"; i=$$((i + 1)); done
	GOOS=js GOARCH=wasm $(GO) build -o "$(BUILD_DIR)/navbench.wasm" ./cmd/navbench
	GOOS=js GOARCH=wasm $(GO) run -exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/navbench
	mkdir -p "$(BUILD_DIR)/navigation-web"
	cp "$(BUILD_DIR)/navbench.wasm" "$(BUILD_DIR)/navigation-web/"
	install -m 0644 "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(BUILD_DIR)/navigation-web/"
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-collide.mjs "$(BUILD_DIR)/navigation-web" "$(BENCHMARK_REPEATS)" navbench

.PHONY: benchmark-skirmish
benchmark-skirmish: ## Measure a 128 against 128 battle natively, in Node as WebAssembly, and in Chromium
	$(GO) build -o "$(BUILD_DIR)/skirmishbench" ./cmd/skirmishbench
	i=0; while [ $$i -lt "$(BENCHMARK_REPEATS)" ]; do "$(BUILD_DIR)/skirmishbench"; i=$$((i + 1)); done
	GOOS=js GOARCH=wasm $(GO) build -o "$(BUILD_DIR)/skirmishbench.wasm" ./cmd/skirmishbench
	GOOS=js GOARCH=wasm $(GO) run -exec="$$($(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/skirmishbench
	mkdir -p "$(BUILD_DIR)/skirmish-web"
	cp "$(BUILD_DIR)/skirmishbench.wasm" "$(BUILD_DIR)/skirmish-web/"
	install -m 0644 "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$(BUILD_DIR)/skirmish-web/"
	PLAYWRIGHT_BROWSERS_PATH="$(PLAYWRIGHT_CACHE)" $(NODE) scripts/benchmark-collide.mjs "$(BUILD_DIR)/skirmish-web" "$(BENCHMARK_REPEATS)" skirmishbench
