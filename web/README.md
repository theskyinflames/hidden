# web — browser harness for the WASM module

The Web Worker harness that runs `cmd/hidden-wasm` off the UI thread and exposes
the Promise-returning API the UI ([UI.md](../UI.md)) imports. This is **Layer 1**
of the frozen contract in [WASM_API.md](../WASM_API.md); the raw synchronous
exports it wraps are **Layer 2**.

```
UI code
  │  import hidden from "./hidden.js"
  │  hidden.hide(...) / hidden.reveal(...)   → Promise      (main thread)
  ▼
hidden.js            main-thread wrapper: worker mgmt + id correlation
  │  postMessage ⇄ (this file's protocol)
  ▼
hidden.worker.js     owns the wasm instance; runs Argon2 here, not on the UI thread
  │  self.hiddenHide / self.hiddenReveal      (sync raw exports)
  ▼
hidden.wasm          cmd/hidden-wasm  →  internal/app  →  internal/lib
```

## Files

| File | Committed? | What |
| --- | --- | --- |
| `index.html` / `styles.css` / `app.js` | yes | the UI (Step 2, [UI.md](../UI.md)) — imports `hidden.js` and `i18n.js` |
| `i18n.js` | yes | bundled en/ca/es dictionaries + `t()`; no runtime fetch |
| `hidden.js` | yes | main-thread API (`hide` / `reveal` / `ready`) |
| `hidden.worker.js` | yes | the Web Worker; loads and drives the wasm |
| `hidden.wasm` | no (built) | `make wasm` → `GOOS=js GOARCH=wasm` build of `cmd/hidden-wasm` |
| `wasm_exec.js` | no (built) | copied by `make wasm` from this Go toolchain's `$GOROOT/lib/wasm/` |
| `smoke.html` | no (throwaway) | headless harness smoke page (gitignored) |

`hidden.wasm` and `wasm_exec.js` are build outputs (gitignored) so the committed
JS never drifts from the Go module or the toolchain. Regenerate both with:

```sh
make wasm
```

## Build & serve

```sh
make wasm                 # produces web/hidden.wasm and web/wasm_exec.js
python3 -m http.server 8000 --directory web
# open http://localhost:8000/  → the Hide / Reveal UI (index.html)
```

`wasm_exec.js` must come from the **same toolchain** that built `hidden.wasm` —
`make wasm` copies the matching one, so don't hand-swap it.

## The postMessage protocol

Deliberately small: one numeric `id` correlates each request with its response.
This is an implementation detail of the wrapper — the UI never sees it, only the
`hidden.*` Promises.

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
