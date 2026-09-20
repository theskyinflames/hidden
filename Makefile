default: test lint

build:
	go build -o bin/hidden ./cmd/hidden

# Build the browser adapter into web/ (see WASM.md / WASM_API.md / web/README.md)
# and copy the matching wasm_exec.js from this Go toolchain, so the committed JS
# harness stays in lockstep with the module and the toolchain.
wasm:
	GOOS=js GOARCH=wasm go build -o web/hidden.wasm ./cmd/hidden-wasm
	rm -f web/wasm_exec.js
	cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js
	chmod u+w web/wasm_exec.js

install:
	cd cmd/hidden && go install .

# Serve the browser app locally through cmd/hidden-web, with the same security
# headers the deployed container sends (see DOCKERIZE_AND_DEPLOY.md). Builds the
# WASM module first, since web/ is incomplete without it. Override the port with
# `make serve PORT=9000`.
PORT ?= 8000
serve: wasm
	go run ./cmd/hidden-web -dir web -port $(PORT)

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
dist: wasm
	rm -rf $(DIST)
	go run ./cmd/hidden-web -dir web -dist $(DIST)

# Container image (see DOCKERIZE_AND_DEPLOY.md). The build stage produces the
# WASM module, the server and the precompressed assets, so `image` works from a
# clean checkout with nothing built first. Override the tool with
# `make image CONTAINER=docker`.
IMAGE     ?= hidden-web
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
