default: test lint

build:
	go build -o bin/hddn ./cmd/hddn

# The native desktop app (see README.md). Pure Go, no cgo: cross-compile with
# e.g. `make desktop GOOS=windows`.
desktop:
	go build -o bin/hddn-desktop ./cmd/hddn-desktop

# The flags every path that ships the module builds it with. The Dockerfile
# passes these to both its builds; `make wasm` did not, so `make dist`
# published a module ~200 KB larger than the image's -- debug data downloaded
# by every visitor and read by none. Defined once here so the two deployment
# paths cannot drift again.
#
# -trimpath strips local filesystem paths (smaller, and reproducible off this
# machine), -ldflags="-s -w" drops the symbol table and DWARF, and
# -buildvcs=false keeps the commit out of the binary -- the Dockerfile needs
# that because the build context has no .git, and matching it here is what
# makes the two builds comparable at all.
RELEASE_FLAGS ?= -trimpath -buildvcs=false -ldflags="-s -w"

# Build the browser adapter into web/ (see WASM.md / WASM_API.md / web/README.md)
# and copy the matching wasm_exec.js from this Go toolchain, so the committed JS
# harness stays in lockstep with the module and the toolchain.
#
# Built with RELEASE_FLAGS even for `make serve`, so local development exercises
# the bytes the site actually serves. Override with `make wasm RELEASE_FLAGS=`
# for a module with symbols and DWARF intact.
wasm:
	GOOS=js GOARCH=wasm go build $(RELEASE_FLAGS) -o web/hddn.wasm ./cmd/hddn-wasm
	rm -f web/wasm_exec.js
	cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js
	chmod u+w web/wasm_exec.js

# Render the repo's markdown into the HTML fragments the app's document tabs
# load. Build time, never request time: this is what lets cmd/hddn-web stay a
# standard-library-only file server while the site still shows formatted prose.
#
# One target rather than one per document, so adding a tab is a line here and a
# line in assetNames rather than a new rule to forget to wire into dist.
docs:
	go run ./cmd/specgen -in SPEC.md  -out web/spec.html
	go run ./cmd/specgen -in ABOUT.md -out web/about.html

install:
	cd cmd/hddn && go install .

# Serve the browser app locally through cmd/hddn-web, with the same security
# headers the deployed container sends (see DOCKERIZE_AND_DEPLOY.md). Builds the
# WASM module first, since web/ is incomplete without it. Override the port with
# `make serve PORT=9000`.
PORT ?= 8000
serve: wasm docs
	go run ./cmd/hddn-web -dir web -port $(PORT)

# Assemble the deployable static site in dist/ (see DOCKERIZE_AND_DEPLOY.md):
# the allowlisted assets plus a _headers file generated from the same
# setSecurityHeaders the container sends, so the two deployment paths cannot
# disagree about the Content-Security-Policy.
#
# Nothing is precompressed here -- a static host compresses on the fly and
# ignores .br/.gz siblings, which is the one thing this path gives up against
# the image below. The directory is removed first so an asset dropped from the
# allowlist cannot survive in a previous build's output.
#
# .PHONY because this is the one target that shares a name with the directory
# it creates: without it, make would consider `dist` up to date as soon as
# dist/ exists.
DIST ?= dist
.PHONY: dist
dist: wasm docs
	rm -rf $(DIST)
	go run ./cmd/hddn-web -dir web -dist $(DIST)

# Container image (see DOCKERIZE_AND_DEPLOY.md). The build stage produces the
# WASM module, the server and the precompressed assets, so `image` works from a
# clean checkout with nothing built first. Override the tool with
# `make image CONTAINER=docker`.
IMAGE     ?= hddn-web
CONTAINER ?= podman

image:
	$(CONTAINER) build -t $(IMAGE) .

# Run it the way the deployment does: unprivileged, read-only root filesystem,
# no capabilities. This is also the PORT-environment path every container
# runtime uses to tell the server where to listen.
image-run: image
	$(CONTAINER) run --rm --read-only --cap-drop=ALL \
		-p $(PORT):8080 -e PORT=8080 $(IMAGE)

# The other port path: arguments after the image name are appended to the
# image's ENTRYPOINT, so -port reaches the server and takes precedence over the
# PORT baked into the image.
image-run-flag: image
	$(CONTAINER) run --rm --read-only --cap-drop=ALL \
		-p $(PORT):9090 $(IMAGE) -port 9090

test:
	go test -race ./...

lint:
	golangci-lint run
	go mod tidy -v
