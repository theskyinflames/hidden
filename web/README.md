# web — browser harness for the WASM module

The Web Worker harness that runs `cmd/hddn-wasm` off the UI thread and exposes
the Promise-returning API the UI ([UI.md](../UI.md)) imports. This is **Layer 1**
of the frozen contract in [WASM_API.md](../WASM_API.md); the raw synchronous
exports it wraps are **Layer 2**.

```
UI code
  │  import hddn from "./hddn.js"
  │  hddn.hide(...) / hddn.reveal(...)   → Promise      (main thread)
  ▼
hddn.js            main-thread wrapper: worker mgmt + id correlation
  │  postMessage ⇄ (this file's protocol)
  ▼
hddn.worker.js     owns the wasm instance; runs Argon2 here, not on the UI thread
  │  self.hddnHide / hddnReveal / hddnCapacity   (sync raw exports)
  ▼
hddn.wasm          cmd/hddn-wasm  →  internal/app  →  internal/lib
```

## Files

| File | Committed? | What |
| --- | --- | --- |
| `index.html` / `styles.css` / `app.js` | yes | the UI (Step 2, [UI.md](../UI.md)) — imports `hddn.js` and `i18n.js` |
| `i18n.js` | yes | bundled en/ca/es dictionaries + `t()`; no runtime fetch |
| `hddn.js` | yes | main-thread API (`hide` / `reveal` / `capacity` / `ready`) |
| `hddn.worker.js` | yes | the Web Worker; loads and drives the wasm |
| `hddn.wasm` | no (built) | `make wasm` → `GOOS=js GOARCH=wasm` build of `cmd/hddn-wasm` |
| `wasm_exec.js` | no (built) | copied by `make wasm` from this Go toolchain's `$GOROOT/lib/wasm/` |
| `spec.html` / `about.html` | no (built) | `make docs` → `SPEC.md` / `ABOUT.md` rendered by `cmd/specgen`; fetched by the Spec / About tabs |
| `smoke.html` | no (throwaway) | headless harness smoke page (gitignored) |

`hddn.wasm`, `wasm_exec.js`, `spec.html` and `about.html` are build outputs
(gitignored) so the committed files never drift from the Go module, the
toolchain or the markdown. Regenerate them with:

```sh
make wasm docs
```

## Build & serve

```sh
make serve                # make wasm + make docs, then serve web/ via cmd/hddn-web
# open http://localhost:8000/  → the Hide / Reveal UI (index.html)
```

`make serve` sends the same security headers (CSP included) as production, so a
policy problem shows up locally. Any static file server works for a quick look,
but without those headers.

`wasm_exec.js` must come from the **same toolchain** that built `hddn.wasm` —
`make wasm` copies the matching one, so don't hand-swap it.

## The postMessage protocol

Deliberately small: one numeric `id` correlates each request with its response.
This is an implementation detail of the wrapper — the UI never sees it, only the
`hddn.*` Promises.

**Worker → main, lifecycle (no `id`):**

```js
{ type: "ready" }                       // wasm loaded and exports are callable
{ type: "error", message: string }      // boot failed (e.g. wasm fetch/instantiate)
```

**Main → worker, request:**

```js
{ id: number, op: "hide",     image: Uint8Array, secret: Uint8Array, seed: Uint8Array, opts?: HideOpts }
{ id: number, op: "reveal",   image: Uint8Array, seed: Uint8Array }
{ id: number, op: "capacity", image: Uint8Array, opts?: { maxDimension?: number } }
```

**Worker → main, response** (the raw export's return value, forwarded verbatim
with the same `id`; on success a `data.buffer`, when present, is transferred back
to avoid a copy):

```js
{ id, ok: true,  data: Uint8Array, deriveMs: number }  // hide / reveal
{ id, ok: true,  maxBytes: number }                    // capacity
{ id, ok: false, code: string, message: string }       // code per WASM_API.md
```

Inputs are passed by **structured clone** (copied, not transferred) so a call
never detaches the caller's buffers. `opts`, results, and the error `code` table
are all defined in [WASM_API.md](../WASM_API.md) — this file only defines the
envelope that carries them.

### On "progress"

Go's Argon2id call is a single blocking, non-cancellable computation — there is
no incremental progress to report. The honest UX is a **pending / indeterminate**
state (the Promise is unresolved) rather than a fake percentage. If a future
build ever exposes progress from inside the derivation, it would arrive as
additional `{ id, type: "progress", … }` worker messages; none are emitted today.
