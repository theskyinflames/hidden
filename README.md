# hddn

![Go Version](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)
![Status](https://img.shields.io/badge/status-active-brightgreen)
![Security](https://img.shields.io/badge/security-hardened-brightgreen)
![Crypto](https://img.shields.io/badge/crypto-Argon2id%20%2B%20XChaCha20--Poly1305-informational)

`hddn` is a secrets obfuscator: it hides an encrypted secret — a password,
API key, recovery code, private note, connection string, or any short text —
inside the pixels of an ordinary photo. Give it a PNG or JPEG carrier image,
the secret text, and a passphrase; it produces a PNG that looks identical to
the original but carries the encrypted secret in its least-significant bits.
The same passphrase gets the secret back out, so you can stash and retrieve
secrets as often as you like.

It comes in three forms that share the exact same crypto and steganography core:

- **A command-line tool** (`hddn`) — for the terminal.
- **A desktop app** (`hddn-desktop`) — a native window for macOS, Windows and
  Linux, built with the [Shirei](https://github.com/hasenj/go-shirei) GUI
  framework. Like the CLI it works on local files and never touches the network.
- **A browser app** (`web/`) — the *same* Go code compiled to WebAssembly and
  run **entirely in the user's browser tab**. The passphrase, the secret, and
  the image never leave the page; it works offline. This is the friendly,
  non-technical front end for everyday use.

## Why real steganography

It's not enough to just encrypt a secret well — if the encrypted output is
an obviously synthetic image (e.g. a flat grid of colored blocks), anyone
who sees it immediately knows it's "a data blob" worth attacking, and
metadata like the image's own dimensions can leak the length of the hidden
secret.

`hddn` avoids that by embedding the secret into an actual photo you
supply, adjusting the R/G/B channels by at most 1 (in their least-significant
bit) — invisible to the eye — instead of generating a new image from scratch.
The output's dimensions come from your carrier photo, not from the secret's
length.

## How it works

**Encryption:**
1. Argon2id derives a master key from your passphrase and a random 16-byte
   salt. The CLI default (time=3, memory=256 MiB, threads=4) sits well above
   RFC 9106's memory-constrained profile; the browser default is retuned to
   128 MiB / time=6 (same brute-force work and latency, half the peak memory
   for mobile). Either can be overridden, and — crucially — the chosen
   parameters are stored in the image, so `reveal` reproduces the key without
   any flags and an image made by the CLI decodes in the browser and vice versa.
2. HKDF splits the master key into two independent 32-byte keys: one for
   encryption, one for choosing where in the image to hide data. Neither
   key can be derived from the other.
3. The secret is padded to a multiple of 64 bytes (so ciphertext length
   doesn't reveal the exact secret length) and sealed with
   XChaCha20-Poly1305, using a random 24-byte nonce. The extended nonce
   makes nonce reuse practically impossible even across many encryptions
   with the same key — a real limitation of AES-GCM's 96-bit nonce that
   this avoids entirely. The header and salt are passed as authenticated
   associated data, so the format version is cryptographically bound to the
   ciphertext and any tampering with them fails as an authentication error
   rather than a silent wrong-key decrypt.

**Hiding:**
1. A small versioned header (magic + format version + KDF id + the exact
   Argon2 parameters used) and the salt are written to a fixed location in
   the image. Neither is secret — salts never are, and the header only
   records how to reproduce the keys. Storing the parameters means changing
   the defaults later never makes an existing image undecodable: `reveal`
   derives keys with the params the image was made with, and refuses images
   whose header it doesn't recognize.
2. The nonce and ciphertext are scattered across the image's remaining
   pixels in an order derived from the permutation key, using a
   ChaCha20-keystream-seeded shuffle. Without the passphrase, an observer can
   tell the image came from this tool (because of the fixed header/salt
   slot) but not where the actual secret lives in the pixel grid.
3. Each carried bit lands in the low bit of one R/G/B channel (alpha is left
   alone) using LSB *matching*: if the low bit already matches, the pixel is
   untouched; otherwise the channel is nudged by ±1 (direction chosen at
   random). This keeps the change within ±1 in one channel — invisible to the
   eye — while avoiding the pairs-of-values artifact that plain LSB
   *replacement* leaves for chi-square / sample-pair steganalysis to find.

JPEG input is decoded and re-encoded fine, but the **output is always
PNG**: JPEG's lossy compression would destroy the hidden bits, so there is
no lossy round-trip to worry about.

## What it's made of

The code is layered so the security-critical core is written once and reused by
every front end — no adapter re-implements any crypto or steganography:

```
internal/lib    crypto (Argon2id, HKDF, XChaCha20-Poly1305) + LSB-matching stego
    ▲
internal/app    CQS use cases: HideHandler (command) / RevealHandler (query),
    │           pure and in-memory — no files, no terminal
    ├───────────────┬──────────────────┬────────────────────┐
cmd/hddn        cmd/hddn-desktop   cmd/hddn-wasm          web/
(CLI adapter)   (Shirei GUI)       (syscall/js adapter)   (Web Worker + plain HTML/JS UI)
```

- **`internal/lib`** — the crypto and stego primitives, plus bounded image
  decode and atomic file writes.
- **`internal/app`** — the two use cases as CQS handlers over `lib`. They take
  in-memory inputs (`*image.NRGBA` + `[]byte`) and return values, so they're
  unit-testable without a terminal or filesystem.
- **`cmd/hddn`** — the CLI: flag parsing, interactive passphrase prompt, file
  I/O → the `app` handlers.
- **`cmd/hddn-desktop`** — the native desktop app: a Shirei window whose forms
  drive the same `app` handlers, with Argon2 run off the UI thread.
- **`cmd/hddn-wasm`** — a thin `syscall/js` adapter (`GOOS=js GOARCH=wasm`)
  exposing the same handlers to JavaScript. See
  [`WASM_API.md`](WASM_API.md) for the frozen JS API contract.
- **`web/`** — the browser front end: a Web Worker runs the WASM off the UI
  thread (Argon2 is slow), and a plain HTML + ES-module UI drives it. No
  JavaScript build step, no npm, no runtime network calls. See
  [`web/README.md`](web/README.md).
- **`cmd/hddn-web`** — a standard-library-only static file server for `web/`
  that sends the security headers (CSP, HSTS, …), and with `-dist` assembles
  the deployable static site. It never imports `lib` or `app`. See
  [`DOCKERIZE_AND_DEPLOY.md`](DOCKERIZE_AND_DEPLOY.md).
- **`cmd/specgen`** — a build-time tool that renders `SPEC.md` and `ABOUT.md`
  into the HTML fragments behind the app's *Spec* and *About the author* tabs.

The dependency footprint is deliberately small (`golang.org/x/crypto`,
`golang.org/x/term`, `goldmark` for the build-time Markdown rendering only,
`testify` for tests). Shirei and its dependencies are linked only into
`hddn-desktop`; the CLI, the WASM module and the web server never import them.

## Using the CLI

```sh
make install   # installs the `hddn` binary
```

```sh
hddn hide   -in cover.png -out secret.png -text-file secret.txt
hddn reveal -in secret.png
```

The passphrase is always typed interactively (masked, confirmed twice on
`hide`) — it's never accepted as a flag or environment variable, so it can't
leak into shell history or `ps` output. The secret comes from `-text-file`.
There's also an inline `-text` flag for quick testing, but because it leaks the
secret into shell history and the process list it's refused unless you also pass
`-unsafe-text`.

Output is written atomically (temp file + rename), so a failure mid-write
never truncates or corrupts the destination. `hddn` refuses to write over
the input or any existing file unless you pass `-force`.

A PNG's size scales with its pixel count, and a secret needs far fewer pixels
than a full-resolution photo. `hide -max-dimension N` downscales the carrier
(preserving aspect ratio, so neither side exceeds N) *before* embedding, which
can shrink the output dramatically — e.g. a 1600×1200 carrier drops from ~2.9 MB
to ~0.2 MB at `-max-dimension 512`. Downscale too far and the carrier won't have
capacity for the secret (`hide` errors cleanly if so).

## Using the desktop app

```sh
make desktop          # builds bin/hddn-desktop
./bin/hddn-desktop
```

It needs no cgo, so it cross-compiles for macOS, Windows and Linux from any
machine (`GOOS=windows go build ./cmd/hddn-desktop`). The window follows the
system's light/dark appearance. The two flows mirror the CLI:

- **Hide** — pick a carrier PNG or JPEG with the built-in file browser, type the
  secret and a masked, double-confirmed passphrase, and save the stego PNG
  (by default next to the carrier as `<name>.hddn.png`). *Advanced settings*
  exposes the Argon2id cost and the downscale size, defaulting to the CLI's.
- **Reveal** — pick the stego PNG and enter the passphrase; the secret is shown
  masked, with show / copy / clear.

The same output safety rules apply: writes are atomic, and the app refuses to
write over the carrier or an existing file unless *Overwrite* is ticked.

`hddn-desktop -png out.png [-reveal]` renders one frame headlessly and exits,
which is handy for checking the layout without opening a window.

## Using the browser app

It is live at **<https://hddn.dev/>**. To run it locally:

```sh
make serve            # builds web/hddn.wasm + wasm_exec.js and the doc tabs,
                      # then serves web/ with the production security headers
# open http://localhost:8000/
```

Everything runs locally in the tab — it needs no backend and works offline once
loaded. The UI is available in English, Catalan and Spanish. The two flows
mirror the CLI:

- **Hide** — drag in a carrier photo, type the secret and a masked,
  double-confirmed passphrase, optionally pick a downscale size (a live counter
  shows the maximum secret the carrier can hold), then download the stego PNG.
- **Reveal** — drop the stego PNG, enter the passphrase, and the secret is
  recovered — kept masked behind a "Show secret" toggle, with copy / download /
  clear.

Two more tabs show the image format specification ([`SPEC.md`](SPEC.md)) and
[`ABOUT.md`](ABOUT.md), both rendered at build time.

Wrong passphrase, a tampered image, and an unrecognised format all surface the
same generic message, preserving the CLI's no-oracle behaviour. See
[`UI.md`](UI.md) and [`WASM.md`](WASM.md) for the product plan and internals.

The site is deployed as static files to Cloudflare Pages by CI on every push to
`main`; a container image is also built and published. How and why is in
[`DOCKERIZE_AND_DEPLOY.md`](DOCKERIZE_AND_DEPLOY.md).

## Known limitations

The security remediation plan in [`SECURITY_TODO.md`](SECURITY_TODO.md) has been
fully implemented (bounded-memory decode, a versioned self-describing header,
strong tunable Argon2id, secret zeroization, LSB matching, atomic writes,
and AEAD-bound metadata). What remains are inherent trade-offs, not unfinished
work:

- LSB matching defeats the classic pairs-of-values detectors (chi-square, RS,
  sample-pair), but not more advanced adaptive/matrix-embedding steganalysis,
  which could still flag *that* a PNG likely carries a payload. The passphrase is
  still required to locate or read it.
- One secret per image; hiding a second overwrites the first.
- Capacity is bounded by carrier resolution: both front ends report the max
  size and refuse cleanly if the image is too small.
- Argon2id parameters are configurable and persisted per image, but tuning
  them to your hardware is manual — there's no automatic calibration.
- The passphrase, derived keys, and plaintext secret are held in `[]byte` and
  wiped after use, but this is best-effort: Go's GC can copy values around the
  heap, there's no `mlock` yet (so secrets may hit swap), and the runtime gives
  no volatile-write guarantee. It shrinks the exposure window rather than
  eliminating it. **The desktop app is weaker than the CLI here**: its text
  fields hold the passphrase and secret as Go strings while you type, which
  can't be wiped — the app drops them after each operation, but the CLI is the
  stricter choice. **In the browser this is weaker still** — a JS/GC/WASM runtime
  gives even less control over copies, so the in-product copy says so plainly.

## License

[MIT](LICENSE). The format specification ([`SPEC.md`](SPEC.md)) and the
conformance vectors in [`spec-vectors/`](spec-vectors/) are published under the
same terms — re-implement the format freely; that is what they are for.

**Not independently audited.** The crypto is built from standard, well-regarded
primitives (Argon2id, HKDF, XChaCha20-Poly1305) via `golang.org/x/crypto`, and
the reasoning behind each choice is written down in
[`SECURITY_TODO.md`](SECURITY_TODO.md) — but no third party has reviewed this
code. Treat it accordingly.
