# Frozen JS API contract — `hidden` WASM module

**Status: frozen (v1).** This is the authoritative interface between the browser
UI ([UI.md](UI.md)) and the WASM module ([WASM.md](WASM.md)). The real adapter
(`cmd/hidden-wasm`) implements it; the UI codes against it. Changing a signature,
a result field, or an error `code` here is a breaking change and needs a version
bump (`v2`), not an edit.

It is deliberately grounded in the code that already exists: the CQS handlers
(`app.HideHandler` / `app.RevealHandler`), `lib.KDFParams`, `lib.Downscale`, and
the `lib` error sentinels. The WASM module is a thin `syscall/js` adapter over
those — it adds no logic, so this contract is a faithful projection of the Go
surface, not a new design.

---

## Two layers

The UI never talks to the raw WASM export directly, because Argon2 must run in a
**Web Worker** (see [WASM.md](WASM.md) — it's ~7× slower than native and would
freeze the tab). So there are two layers, and only the top one is what UI code
imports.

```
UI code
  │  hidden.hide(...) / hidden.reveal(...)   ← Promise-returning, main thread
  ▼
JS wrapper  (postMessage ⇄ Web Worker)
  │  hiddenHide(...) / hiddenReveal(...)      ← synchronous raw WASM export
  ▼
cmd/hidden-wasm  (syscall/js)  →  app.HideHandler / app.RevealHandler  →  internal/lib
```

- **Layer 1 — `hidden.*` (what the UI uses).** Async, Promise-returning. Defined
  below. This is the frozen surface.
- **Layer 2 — `hiddenHide` / `hiddenReveal` (raw export, runs inside the
  Worker).** Synchronous, returns the result object described below. UI code must
  not call these directly. The Worker↔main postMessage envelope is an
  implementation detail of the wrapper (defined with the Worker-harness to-do in
  [WASM.md](WASM.md)), not part of this contract — only the `hidden.*` shape is
  frozen.

The result and error **shapes are identical across both layers**; only sync-vs-
Promise differs. The spike (`spike/wasm/main_wasm.go`) already implements Layer 2
in the `{ok, deriveMs, data}` / `{ok:false, error}` form; the frozen error object
below (`code` + `message`) is the small delta the real adapter adds.

---

## Layer 1 — the frozen UI API

Everything the UI touches is `Uint8Array`. The UI never sees crypto, keys, salts,
headers, or nonces.

```ts
hidden.hide(
  image: Uint8Array,          // carrier PNG or JPEG bytes
  secret: Uint8Array,         // the secret to hide (e.g. UTF-8 seed phrase)
  seed: Uint8Array,           // the passphrase
  opts?: HideOpts,
): Promise<HideResult>

hidden.reveal(
  image: Uint8Array,          // stego PNG bytes (PNG only — output is always PNG)
  seed: Uint8Array,           // the passphrase
): Promise<RevealResult>

hidden.capacity(              // additive to v1 (new function, no existing signature changed)
  image: Uint8Array,          // carrier PNG or JPEG bytes
  opts?: { maxDimension?: number },
): Promise<{ maxBytes: number }>  // largest secret that hide can embed after downscaling

hidden.ready: Promise<void>   // resolves once the WASM module is loaded & callable
```

### `HideOpts` (all fields optional)

```ts
type HideOpts = {
  maxDimension?: number       // downscale carrier so neither side exceeds N px
                              //   before hiding. 0 / undefined = no downscale.
                              //   Maps to lib.Downscale (CLI: -max-dimension).
  argon?: {
    memoryMiB?: number        // Argon2id memory in MiB   (CLI: -argon-memory)
    time?: number             // Argon2id passes          (CLI: -argon-time)
    threads?: number          // Argon2id lanes           (CLI: -argon-threads)
  }
}
```

- Omitted `argon` fields fall back to the module's built-in **web default**
  (`webDefaultKDFParams`, **128 MiB / time 6 / 4 threads / 32-byte key**) — half
  the CLI's 256 MiB memory with double the passes, so the brute-force work
  (memory×time) and the derivation latency match the CLI default while halving
  peak memory for future mobile survivability. The versioned header persists the
  actual params per image, so `reveal` always reproduces the right key
  regardless of the current default, and images made by the CLI (256 MiB) and by
  the browser (128 MiB) each decode anywhere.
- `memoryMiB` is **MiB** (matching the CLI flag); the adapter multiplies by 1024
  into `KDFParams.Memory` (KiB). `KeyLen` is not exposed — it stays at the
  32-byte default.
- Invalid params (e.g. `time` < 1, `threads` < 1, memory < 8·threads KiB) are
  rejected with `code: "INVALID_ARGS"` (see `lib.KDFParams.Validate`).

### Results

```ts
type HideResult = {
  ok: true
  data: Uint8Array            // the stego PNG bytes, ready to download
  deriveMs: number            // Argon2 derivation time (progress/telemetry only)
}

type RevealResult = {
  ok: true
  data: Uint8Array            // the recovered secret bytes (UTF-8 decode for text)
  deriveMs?: number           // advisory; adapter MAY measure it around Handle
}
```

### Errors

Both functions **reject** their Promise (Layer 2 returns `{ok: false, …}`) with:

```ts
type HiddenError = {
  ok: false
  code: ErrorCode
  message: string             // human-readable; for WRONG_SEED it is exactly
                              // "wrong seed or corrupted image"
}
```

| `code` | Meaning | Maps to | Which call |
| --- | --- | --- | --- |
| `WRONG_SEED` | Wrong seed **or** tampered/corrupted ciphertext — **unified, no oracle** | `lib.ErrWrongSeed` | reveal |
| `UNKNOWN_FORMAT` | Not a `hidden` image (magic mismatch) | `lib.ErrUnknownFormat` | reveal |
| `UNSUPPORTED_VERSION` | Header version this module can't decode | `lib.ErrUnsupportedVersion` | reveal |
| `CAPACITY` | Carrier too small for this secret | `lib.ErrCapacity` | hide |
| `IMAGE_TOO_LARGE` | Carrier dimensions out of bounds | `lib.ErrImageTooLarge` | both |
| `DECODE` | Bytes aren't a valid PNG/JPEG | image decode failure | both |
| `INVALID_ARGS` | Bad arg count/type, or invalid Argon2 params | argument/param validation | both |
| `INTERNAL` | Anything else (unexpected) | fallback | both |

---

## No-oracle rules the UI MUST preserve

These carry the CLI's security posture across the boundary. They are part of the
contract, not UI polish.

1. **`WRONG_SEED` is deliberately ambiguous.** It means *either* a wrong
   passphrase *or* a tampered image, and the module never tells you which — this
   denies an attacker a seed-guessing oracle. The `message` is always the exact
   string `"wrong seed or corrupted image"`.
2. **On `reveal`, present `WRONG_SEED`, `UNKNOWN_FORMAT`, and
   `UNSUPPORTED_VERSION` with the same generic user-facing copy** ("wrong seed or
   corrupted image"). The distinct `code`s exist so the app *can* branch
   internally (e.g. telemetry), but the user-visible outcome must be identical —
   per [UI.md](UI.md). (These format errors are not themselves seed oracles: the
   fixed header/salt slot already makes "this came from `hidden`" observable to
   anyone, as the README notes. The security-sensitive collapse is wrong-seed vs
   right-seed-tampered, both of which are already `WRONG_SEED`.)
3. **`CAPACITY`, `IMAGE_TOO_LARGE`, and `DECODE` are actionable** and *should* get
   specific, friendly copy ("use a larger image / reduce downscaling", "that file
   isn't a PNG/JPEG"). They carry no secret information.

---

## Ownership & zeroization (honest limits)

- The caller owns `image`, `secret`, and `seed` and should scrub them when done.
  The adapter copies bytes across the JS↔Go boundary and wipes only the key
  material it derives internally (mirroring the handlers).
- **Zeroization is best-effort and weaker than the CLI** in a JS/GC + WASM
  environment: neither the JS engine nor the Go WASM runtime gives control over
  copies they make, and there is no `mlock`. The product copy must say so — do
  not claim the CLI's wiping guarantees. (See [WASM.md](WASM.md) caveats.)

---

## What is intentionally NOT in this contract

- **Worker postMessage envelope / progress events** — belongs to the Worker-
  harness to-do in [WASM.md](WASM.md); the UI only sees `hidden.*` Promises.
- **The chosen web Argon2 default value** — decided: **128 MiB / time 6**
  (`webDefaultKDFParams`), preserving the CLI default's work and latency at half
  the peak memory. Mobile UI/testing stays deferred; this default is the
  forward-compatible choice so images hidden now remain revealable on a future
  phone. A value, not a shape — the frozen contract is unaffected.
- **Multiple secrets per image, streaming, cancellation** — out of scope for v1
  (Argon2 derivation isn't cancellable mid-flight anyway).
