# syntax=docker/dockerfile:1.7

# ---------------------------------------------------------------------------
# Build stage.
#
# The WASM module and the loader that drives it are produced here, in one
# stage, deliberately: wasm_exec.js has to come from the same Go toolchain that
# compiled the module, and building both from one image is what guarantees it.
# Nothing in web/ is committed for the same reason -- a stale local copy must
# never shadow the one just built.
# ---------------------------------------------------------------------------
FROM golang:1.26-bookworm@sha256:9fdc884aacc3bec89b20ffc69f4bb369c78210e3e4f600387b5128b12c199f81 AS build

# brotli -q 11 is far too slow to run per request, which is why general-purpose
# static hosts do not offer it. Doing it once, here, takes a cold visit from
# 3.91 MB to about 833 KB.
RUN apt-get update \
 && apt-get install -y --no-install-recommends brotli \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -ldflags="-s -w" \
      -o web/hidden.wasm ./cmd/hidden-wasm \
 && cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js

# The document tabs' content, rendered from the repo's markdown. Generated here
# for the same reason wasm_exec.js is: web/ holds no build outputs, so the image
# cannot pick up a stale local copy.
RUN go run ./cmd/specgen -in SPEC.md  -out web/spec.html \
 && go run ./cmd/specgen -in ABOUT.md -out web/about.html

RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" \
      -o /out/hidden-web ./cmd/hidden-web

# The published asset set. It must stay in step with assetNames in
# cmd/hidden-web/site.go, which refuses to start if a file is missing.
#
# Copying an allowlist is what keeps web/README.md and web/smoke.html out of
# the image: they live in the same directory, and an allowlist fails safe where
# deleting them afterwards would not. set -eu so a failed copy aborts the layer
# rather than leaving a half-populated site.
RUN set -eu; \
    ASSETS="index.html spec.html about.html styles.css app.js i18n.js hidden.js hidden.worker.js hidden.wasm wasm_exec.js"; \
    mkdir -p /out/web; \
    cd web && cp $ASSETS /out/web/; \
    cd /out/web && for f in $ASSETS; do brotli -q 11 -k "$f"; gzip -9 -k "$f"; done

# ---------------------------------------------------------------------------
# Runtime stage.
#
# distroless/static: no shell, no package manager, no Go toolchain. There is no
# interactive foothold after an RCE, and the CVE surface is a fraction of
# alpine or nginx. The binary is static (CGO_ENABLED=0) and writes nothing, so
# the container runs read-only with every capability dropped.
#
# No HEALTHCHECK: there is no shell and no curl to run one with. The server
# exposes /healthz for the platform to probe over HTTP instead.
# ---------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

LABEL org.opencontainers.image.title="hidden-web"
LABEL org.opencontainers.image.description="Browser app for hidden: hides an encrypted secret in the pixels of a photo, entirely client-side."
LABEL org.opencontainers.image.source="https://github.com/theskyinflames/hidden"
LABEL org.opencontainers.image.licenses="MIT"

COPY --from=build /out/hidden-web /hidden-web
COPY --from=build /out/web /web

# Above 1024, so the container never needs CAP_NET_BIND_SERVICE. Cloud Run and
# friends overwrite PORT; passing -port as an argument overrides both, because
# arguments appended to `run` are appended to this ENTRYPOINT.
ENV PORT=8080
EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/hidden-web", "-dir", "/web"]
