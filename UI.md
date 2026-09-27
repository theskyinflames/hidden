# Step 2 — Web UI

The browser UI that drives the WASM library from [WASM.md](WASM.md). A first
implementation now exists in `web/` (`index.html` + `styles.css` + `app.js`,
plain HTML + ES-module JS); this document is both the original plan and the
running checklist (see the to-do). Built on Step 1 (the frozen JS API contract
and the `hddn.*` Web Worker harness).

## What this step means

A friendly web app around a scary task. Most crypto holders won't touch a CLI;
the product *is* the UX. Two flows — **hide a secret in an image** and **reveal
it** — presented so a non-technical user can do them safely, entirely in their
browser, ideally offline.

## Architectural constraint: UI → WASM → CQS

The UI is a **presentation layer only**. It never contains crypto or
steganography logic; it calls the two functions the WASM module exposes
(`hddn.hide` / `hddn.reveal`, see [WASM.md](WASM.md)), which in turn call the
CQS `app` handlers. The layering the CLI established is preserved end to end:

```
UI (HTML/JS)  →  hddn.hide / hddn.reveal  →  cmd/hddn-wasm  →  internal/app (CQS)  →  internal/lib
```

The UI only ever handles `File` / `Blob` / `Uint8Array` — image in, image or
secret out. All CPU-heavy work happens in the WASM module inside a **Web
Worker**, so the UI thread stays responsive.

## Scope & principles

- **Offline-first / static.** Ship as a static bundle or PWA that needs no
  network at runtime — a security property (nothing to exfiltrate to) and the
  near-zero hosting story. No analytics that touch inputs; no CDN calls that
  could see anything.
- **Framework-light.** Plain HTML + JavaScript is enough for two flows; no
  framework and no build step (TypeScript was the original plan; the UI
  shipped as plain ES modules). Keep the bundle small (the WASM binary is
  already the heavy asset).
- **Trust through honesty.** The copy must be truthful about what the tool does
  and doesn't guarantee (see caveats). This handles people's secrets;
  overclaiming destroys the trust that is the whole value proposition.

## Flows

### Hide
1. Choose/drag a carrier image (PNG/JPEG).
2. Enter the secret (textarea) and the seed/passphrase (masked, confirmed twice
   — mirrors the CLI).
3. Optional advanced: downscale (`maxDimension`) to shrink output; Argon2 cost.
4. Progress indicator during derivation (seconds — it's intentionally slow).
5. Download the resulting stego PNG. Show that output is always PNG and roughly
   how much the change is (invisible ±1).

### Reveal
1. Choose/drag a stego PNG.
2. Enter the seed (masked).
3. Progress indicator during derivation.
4. Show / copy / download the recovered secret, with a prominent "this is your
   secret, handle carefully" treatment and a clear-on-close.

## UX / security details

- **Seed & secret never leave the page.** No form posts, no autofill into
  network fields, `autocomplete="off"`, no service that sees inputs.
- **Masked entry + double-confirm** on hide, matching the CLI's
  constant-time-compared confirmation.
- **Error copy preserves the no-oracle behaviour:** wrong seed, tampered image,
  and unknown format all present the same generic "wrong seed or corrupted
  image" — never explain *why* it failed.
- **Capacity feedback:** if the carrier is too small (`ErrCapacity`), tell the
  user to use a larger image or reduce downscaling — friendly, actionable.
- **Clear sensitive state** on navigation/close; avoid leaving the secret in
  DOM/history; keep it in memory only as long as needed.
- **Honest caveats in-product:** zeroization is best-effort in a browser; the
  output is a real PNG (don't rename to `.jpg`); this defends against locating/
  reading the secret, not advanced steganalysis proving *something* is embedded.

## Plan (ordered)

1. Wait on Step 1's frozen JS API + Web Worker harness.
2. Wireframe the two flows (hide / reveal) and the advanced options.
3. Static scaffold: HTML/JS, worker wiring, WASM load + ready state.
4. Implement Hide flow end to end against the WASM lib.
5. Implement Reveal flow end to end.
6. Error/edge states (capacity, wrong seed, unsupported format, huge image).
7. Progress/loading UX for the multi-second derivation.
8. Offline/PWA packaging; verify no runtime network calls.
9. Copywriting pass for the honest caveats and safety guidance.
10. Cross-device testing (desktop + mobile browsers).

## To-do

Implemented as plain HTML + ES-module JS (no build step / npm), served from
`web/` alongside the harness. `index.html` + `styles.css` + `app.js`.

- [x] Wireframes for Hide and Reveal — realised directly as the `web/index.html`
      layout (tabs, dropzones, advanced `<details>`, progress, result).
- [x] Static scaffold (HTML/JS) with no runtime network dependency — no CDN,
      external fonts, or fetches beyond the same-origin wasm/worker and the
      Spec / About fragments.
- [x] WASM load + Web Worker bootstrap; "ready" / loading state — the header
      status gates on `hddn.ready`.
- [x] Image input: file picker + drag-and-drop; `accept` type filtering.
- [x] Hide flow: secret + masked/confirmed seed → `hddn.hide` → download PNG.
- [x] Reveal flow: stego PNG + masked seed → `hddn.reveal` → show/copy/download
      secret, behind a "handle carefully" treatment.
- [x] Advanced options: `maxDimension` downscale + Argon2 cost, with defaults
      shown as placeholders.
- [x] Progress UI during derivation (busy spinner); double-submit disabled.
- [x] Error handling mapped from WASM errors; unified wrong-seed/format message
      (no oracle); capacity/decode get actionable copy.
- [x] Clear sensitive state on tab switch / `beforeunload` / Clear buttons;
      `autocomplete=off`. *(In-DOM secret is cleared on demand; residual DOM/GC
      copies are the documented best-effort limit.)*
- [~] Offline/PWA packaging; audit for zero runtime network calls. *(No runtime
      network calls today; the service-worker/manifest PWA wrapper is still to
      add.)*
- [x] Honest caveat copy (best-effort wiping, PNG-only output, steganalysis
      scope) — the page footer.
- [ ] Cross-browser + mobile testing (perf and memory from
      [WASM.md](WASM.md) risks) — pending real devices.
- [x] Multi-language UI: English, Catalan, Spanish. All UI copy lives in
      per-locale dictionaries bundled in `web/i18n.js` (no runtime fetch, so the
      offline-first / zero-network property holds). Static markup is tagged with
      `data-i18n*` attributes and dynamic JS strings go through `t()`; a header
      language switcher defaults to English for every first-time visitor (the
      browser's language is deliberately not consulted) and persists an explicit
      choice in `localStorage`. UI strings
      only — the secret, seed, and image bytes are never translated or touched.
- [x] *Spec* and *About the author* tabs. Their content is rendered at build
      time from `SPEC.md` and `ABOUT.md` by `make docs` (`cmd/specgen`) into
      `web/spec.html` / `web/about.html`, and fetched same-origin on first use,
      so it is not in the bytes every visitor downloads. Switching to either
      tab clears both flows' sensitive state, like any other tab switch.
- [x] Liability disclaimer: a "no warranty, use at your own risk" notice in the
      footer (all three locales) and a short form of it above the Hide button,
      plus a copyright line.
