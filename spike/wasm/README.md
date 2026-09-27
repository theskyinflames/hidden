# WASM spike

Throwaway spike for the first `WASM.md` to-do: a minimal `GOOS=js GOARCH=wasm`
build of `hide`/`reveal` (calling the CQS `app` handlers, not re-implementing
them) plus a bare test page, used to **measure** binary size, Argon2 derivation
time, and memory before building the real adapter and UI.

This directory is not part of the production build. `main_wasm.go` is
`//go:build js && wasm`; `main_stub.go` keeps `go build ./...` green on the
host toolchain.

## Build & measure

```sh
# from this directory
go run gen_cover.go                                  # regenerate testdata/cover.png
GOOS=js GOARCH=wasm go build -o app.wasm ./          # build the module (gitignored)
node harness.cjs                                     # desktop timing/memory (V8)
```

Browser / mobile (for on-device numbers):

```sh
# serve this directory over http, then open index.html on the target device
python3 -m http.server 8000
```

## Recorded measurements

Machine: Apple Silicon (arm64), Go 1.26.5, Node 26 (V8). Argon2id at the
current default params (**256 MiB, time=3, threads=4**).

| Metric | Value |
| --- | --- |
| WASM binary size (raw) | ~3.9 MB |
| WASM binary size (gzipped) | ~1.1 MB |
| Argon2 derive — native (baseline, this machine) | ~172 ms |
| Argon2 derive — WASM under Node/V8 | ~1247 ms |
| **WASM slowdown vs native** | **~7×** |
| hide wall-clock (WASM) | ~1310 ms |
| reveal wall-clock (WASM) | ~1270 ms |
| Peak WASM linear memory | ~263 MiB |
| Round-trip correctness | ok |
| Wrong seed | rejected, unified "wrong seed or corrupted image" (no oracle) |

Mobile numbers: **not yet measured** — needs a real device via `index.html`
(low/mid-range phone). Expect meaningfully slower than desktop and watch the
~263 MiB peak against phone-browser memory limits.

## Findings & implications

- **Correctness holds in WASM**, reusing the CQS handlers unchanged — the
  architecture carries over as designed.
- **Binary size** (~1.1 MB gzipped) is acceptable with gzip/brotli + caching;
  needs a one-time load strategy, not a blocker.
- **Argon2 is ~7× slower in WASM** (worse than the 2–5× guess) → ~1.3 s on a
  fast desktop. On a low-end phone this could be several seconds and the
  ~263 MiB buffer may strain memory. This is the number that most affects the
  web target:
  - **Must** run derivation in a **Web Worker** so the UI never freezes.
  - Consider a **web-specific Argon2 params** default tuned to a memory/time
    budget that's tolerable on mobile. The versioned header persists per-image
    params (H2/H4), so a different web default still decodes everywhere.
    *(Since decided: the browser defaults to 128 MiB / time 6 — see
    [WASM.md](../../WASM.md).)*
- Peak memory ~263 MiB ≈ the 256 MiB Argon2 buffer; it's the dominant cost and
  the tightest mobile constraint.
