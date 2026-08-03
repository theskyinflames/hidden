# Step 1 — WebAssembly library

Plan for compiling the `hide`/`reveal` use cases to WebAssembly so they run
**entirely in the user's browser**. The adapter (`cmd/hidden-wasm`) and the Web
Worker harness (`web/`, the Promise-returning `hidden.*` API) now exist,
implementing the frozen [WASM_API.md](WASM_API.md) contract; what remains is an
automated in-browser round-trip smoke test and the deferred mobile-params
decision (see the to-do below). Ready to hand to Step 2 ([UI.md](UI.md)).

## What this step means

Ship the tool's logic as a WASM module the browser loads and runs locally. The
crypto (Argon2id, XChaCha20-Poly1305) and steganography execute **on the user's
device**; no seed, secret, or image ever transits a network.

This is what makes a web product viable for a wallet-seed tool: it sidesteps the
two problems a server-side REST API hit (see [REST.md](REST.md)) at once —

- **Server CPU cost → zero.** The 256 MiB / ~1 s Argon2 derivation runs on the
  user's machine, not ours. Hosting is just static files.
- **Security model preserved.** The seed never leaves the browser tab; the app
  can even work fully offline.

## Architectural constraint: the WASM lib calls the CQS layer

The WASM module is **another adapter, alongside `cmd/hidden`** — it does **not**
re-implement any hide/reveal logic. It is a thin `syscall/js` boundary that:

1. receives raw bytes from JavaScript,
2. builds an `app.HideCommand` / `app.RevealQuery`,
3. calls `app.HideHandler.Handle` / `app.RevealHandler.Handle` (the existing
   CQS handlers),
4. renders the result back to JavaScript as bytes.

```
JS (browser)
    │  Uint8Array in / out
    ▼
cmd/hidden-wasm  (syscall/js adapter)   ← NEW, the only new Go code
    │  app.HideCommand / app.RevealQuery
    ▼
internal/app     (CQS handlers)          ← unchanged
    │
    ▼
internal/lib     (crypto + stego)        ← unchanged
```

Crucially, the CQS refactor already did the hard part: `HideHandler`/
`RevealHandler` are pure and in-memory (`*image.NRGBA` + `[]byte` in, image /
`[]byte` out — no `os`, no `term`, no filesystem). The byte-oriented image
functions the adapter needs already exist: `lib.DecodeImage([]byte)` and
`lib.EncodeImage(w io.Writer)`. Only the `os`-bound helpers
(`LoadImage`/`SaveImage`/`WriteFileAtomic`) can't cross to the browser — and the
adapter doesn't need them.

**`cmd/hidden` (the CLI) must keep working throughout.** The WASM module is
*added alongside* it, not a replacement — both are first-class adapters over the
same `app` handlers. Changes to `internal/app` / `internal/lib` made for WASM
must stay backward-compatible for the CLI, and its existing tests must stay
green. If a change would break the CLI, it's the wrong change.

## The JS API contract (frozen)

The WASM module exposes exactly two functions. Everything the UI touches is
`Uint8Array`; the UI never sees crypto.

```
hidden.hide(image: Uint8Array, secret: Uint8Array, seed: Uint8Array, opts?) -> Promise<HideResult>
hidden.reveal(image: Uint8Array, seed: Uint8Array) -> Promise<RevealResult>
```

- `opts` may carry `maxDimension` (downscale before hiding) and the Argon2
  params, matching the CLI flags.
- Errors map to the existing sentinels (`ErrWrongSeed`, `ErrUnknownFormat`,
  `ErrCapacity`, …) surfaced as structured JS errors — preserving the unified
  "wrong seed or corrupted image" no-oracle behaviour.

**The full contract is frozen in [WASM_API.md](WASM_API.md)** — result/error
shapes, the stable error `code` table, `HideOpts`, the two-layer (Promise on the
main thread, sync inside the Web Worker) split, and the no-oracle rules the UI
must preserve. Code the real adapter and the UI against that document; changing
it is a version bump, not an edit.

## Risks to measure first (the spike)

Three unknowns could change the plan; a throwaway build measures all three in
~1 day, before any UI work:

1. **Argon2 speed in WASM.** Expect ~2–5× slower than native (256 MiB / ~1 s →
   possibly several seconds), and it will **freeze the tab** unless run in a
   **Web Worker**. May force a params rethink for the web target.
2. **Binary size.** Standard Go WASM is multi-MB (~1–3 MB gzipped). TinyGo would
   shrink it but almost certainly won't compile the `image` + `argon2` stack.
   Plan for a large binary + a loading strategy.
3. **Mobile memory.** The 256 MiB Argon2 buffer in a 32-bit WASM heap on a phone
   browser is the tightest constraint.

Not expected to be blockers, but measured numbers should precede the UI.

## Honest caveats to carry forward

- **Secret zeroization degrades further** in a JS/GC environment (no control
  over copies the runtime/JS engine makes). Be truthful about it in the product;
  don't claim the CLI's wiping guarantees.
- **Offline-first** is both a security property and the near-zero hosting story:
  ship as a static bundle / PWA that needs no network at runtime.
- Rewriting the crypto in JS (`libsodium.js` / `argon2-browser`) would shrink
  the binary but throws away the audited Go code and re-introduces
  reimplementation risk in security-critical code — **rejected**; reuse the Go
  via WASM.

## Explicitly deferred — not now

- **Remote authentication / authorization per request.** The local-first WASM
  model has no server to authenticate against: everything runs in the user's
  browser, so there is nothing to protect with request auth today. Once the app
  works well enough, a later phase can add remote auth/authz per request (e.g.
  if a licensing/entitlement backend or an optional server-assisted mode is
  introduced). Intentionally out of scope for now — do not build it yet.

## Plan (ordered)

1. **Spike** — throwaway `GOOS=js GOARCH=wasm` build + bare HTML page; measure
   binary size, Argon2 derivation time (desktop + mobile), peak memory.
2. **Freeze the JS API contract** (the two functions above).
3. **Build the real adapter** `cmd/hidden-wasm` reusing the `app` handlers.
4. **Web Worker harness** so derivation never blocks the UI thread.
5. **Wire error mapping** to preserve the no-oracle behaviour.
6. Hand the stable JS API to Step 2 ([UI.md](UI.md)).

## To-do

- [x] Spike: `GOOS=js GOARCH=wasm` build of a minimal `hide`/`reveal`, plus
      `wasm_exec.js` glue and a bare test page. *(#21, in `spike/wasm/`)*
- [~] Measure & record: binary size (raw + gzipped), Argon2 time on desktop and
      a mid/low-end phone, peak memory. *(desktop done — see
      `spike/wasm/README.md`; **mobile numbers still pending** — needs a physical
      device via `spike/wasm/index.html`, which now also prints WASM linear
      memory.)*
- [x] Decide Argon2 params for the web target. **Decided: 128 MiB / time 6**
      (`webDefaultKDFParams` in `cmd/hidden-wasm`) — half the CLI's 256 MiB
      memory, double the passes, so brute-force work (memory×time) and latency
      match the CLI default (~170 ms native each, measured) while peak memory
      halves for future mobile survivability. 128 MiB stays above RFC 9106's
      64 MiB floor. Mobile UI/testing deferred; this is the forward-compatible
      default so images hidden now stay revealable on a future phone. The header
      persists per-image params, so CLI (256 MiB) and browser (128 MiB) images
      each decode anywhere.
- [x] Freeze the JS API contract (`hide`/`reveal` signatures, `opts`, error
      shape). *(frozen in [WASM_API.md](WASM_API.md).)*
- [x] Implement `cmd/hidden-wasm`: `syscall/js` glue → `lib.DecodeImage` →
      `app.HideHandler`/`RevealHandler` → `lib.EncodeImage` → bytes to JS.
- [x] Map `lib` sentinel errors to structured JS errors (keep the unified
      wrong-seed/corrupted message; no oracle). *(`mapping.go` — the
      JS-independent core, host-unit-tested in `mapping_test.go`.)*
- [x] Run derivation in a Web Worker; define the postMessage protocol
      (request/response + progress). *(`web/` — `hidden.worker.js` owns the
      wasm; `hidden.js` is the Promise-returning main-thread API; protocol in
      `web/README.md`. Derivation is a single blocking call, so "progress" is an
      indeterminate pending state, not a percentage — noted there.)*
- [~] Zero/scrub owned byte buffers where possible; document residual limits.
      *(adapter wipes the secret & seed it copies in; the reveal plaintext must
      cross back to JS, so it can't be pre-wiped — residual limits in
      [WASM_API.md](WASM_API.md).)*
- [~] Build/release tooling: reproducible WASM build target in the Makefile
      (`make wasm`) — done; binary hosting/compression (gzip/brotli) + caching
      still to decide.
- [~] Smoke test hide/reveal round-trip in-browser against the same vectors the
      Go tests use. *(JS-independent core unit-tested on the host; a browser
      smoke page (`web/smoke.html`, gitignored) drives a real hide→reveal +
      wrong-seed/garbage checks through the worker — run it via
      `make wasm && python3 -m http.server 8000 --directory web`. Automated
      headless run still pending — no JS runtime on the dev box.)*
- [ ] Keep `cmd/hidden` working: its tests stay green and any `internal/app` /
      `internal/lib` change made for WASM remains backward-compatible for the CLI.
