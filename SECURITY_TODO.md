# Security Weaknesses & Remediation Plan

Audit of the `hddn` steganographic secrets-obfuscation tool. Findings are
ordered by severity. Each item lists **where**, **why it matters**, and a
concrete **fix**. (Historical note: this audit predates the pivot to a generic
secrets obfuscator, so some rationale below is framed around a wallet-seed use
case; the fixes apply unchanged to any secret.)

**Status: all findings below are implemented and merged into `main`.** M3 was
folded into the H1 change (overflow-guarded, bounded slot math) rather than
landing as a separate commit. Each item shipped as its own PR.

Scope reviewed: `lib/crypto.go`, `lib/stego.go`, `lib/image.go`,
`cmd/hddn/main.go`, `README.md`. File paths and line numbers below are as they
were at audit time; the library has since moved to `internal/lib/`, and the
CLI's entry point from `cmd/hidden/` to `cmd/hddn/`.

---

## HIGH

- [x] **H1 — Unbounded memory allocation on image load (DoS + breaks on normal large photos)**
  - **Where:** `lib/stego.go:187` `newSlotStream`, invoked from `Embed`
    (`stego.go:58`) and `ExtractPayload` (`stego.go:86`).
  - **Why:** It eagerly builds `make([]int, width*height*3 - reserved)` —
    the *entire* permutation array — before authentication and before even
    reading the 4-byte length field. A 12 MP phone photo → ~293 MB; 48 MP →
    ~1.15 GB; an attacker-crafted PNG/JPEG with huge declared dimensions can
    exhaust memory during `reveal`. `Dx()*Dy()*3` can also overflow `int` on
    32-bit builds. This hits legitimate large carriers, not just adversarial
    input.
  - **Fix:** Replace the eager full-permutation with an **O(payload)** keyed
    slot selection: draw slot indices from the ChaCha20 keystream and track
    consumed slots in a `map[int]struct{}` (or a bitset sized to the payload),
    re-drawing on collision. Fill ratio is tiny for real secrets, so rejection
    cost is negligible. Add an explicit **max-megapixel bound** and guard the
    `Dx()*Dy()*channelsPerPixel` multiplication against overflow (compute in
    `int64`, reject before allocating). Memory then scales with the secret,
    not the carrier.

- [x] **H2 — No format version or KDF parameters stored in the image**
  - **Where:** Format is implicit across `crypto.go` (Argon2 consts
    `crypto.go:23-28`) and `stego.go` layout; nothing is written to identify
    the scheme.
  - **Why:** Images are meant to be long-lived (wallet seeds kept for years).
    Any future change to Argon2 params, KDF, cipher, or bit-layout makes
    **every previously created image silently undecodable**, with no way to
    detect which scheme an image used. This directly blocks the README's own
    "strengthen params later" advice and any algorithm agility.
  - **Fix:** Define a small **versioned header** embedded at a fixed location
    next to the salt: magic + version byte + KDF id + Argon2 `(time, memory,
    threads)` + key length. `hide` writes current defaults; `reveal` reads the
    header and derives keys with the *stored* params. Reserve the header in the
    capacity math. This is the enabler for H3 and H4.

- [x] **H3 — Sensitive material is never zeroized**
  - **Where:** `crypto.go` `masterKey`/`encKey`/`permKey`; `main.go` `seed` &
    `confirmation` (`[]byte` then copied into an immutable `string(seed)`),
    `secret`, `plaintext`.
  - **Why:** Wallet-grade posture (and the gopilot crypto guidance: "clear
    from memory after use") requires wiping secrets. Derived keys and the
    plaintext seed phrase linger on the heap — exposed to swap, core dumps,
    `/proc` reads, and GC copies.
  - **Fix:** Keep the passphrase as `[]byte` end-to-end (avoid the `string()`
    copy that can never be wiped). Add a `wipe([]byte)` helper and `defer` it
    on `masterKey`, `encKey`, `permKey`, `secret`, `plaintext`, and the seed
    slices. Honestly document residual Go limits (immutable strings, GC
    relocation). Consider `mlock` (via `golang.org/x/sys/unix`) as a later
    hardening step.

- [x] **H4 — Argon2 parameters below wallet-grade and not tunable**
  - **Where:** `crypto.go:23-28` (time=3, memory=64 MiB, threads=4).
  - **Why:** 64 MiB is RFC 9106's *memory-constrained* profile. Derivation
    here is one-shot and interactive (generous latency budget), so this leaves
    brute-force resistance on the table for a high-value secret. Params are
    fixed constants with no override.
  - **Fix:** Raise interactive defaults substantially (e.g. memory
    256 MiB–1 GiB; tune `time` to ~0.5–1 s on target hardware). Expose
    `-argon-memory` / `-argon-time` / `-argon-threads` flags on `hide`, and —
    critically — persist the chosen params via **H2** so `reveal` matches. Add
    a calibration note/helper.

---

## MEDIUM

- [x] **M1 — LSB replacement is detectable by standard steganalysis**
  - **Where:** `stego.go:123` and `stego.go:153`
    (`pix[off] = pix[off]&^1 | bit`).
  - **Why:** LSB *replacement* produces pairs-of-values artifacts detectable
    by chi-square / RS / sample-pair analysis — an analyst can flag "this PNG
    likely carries hidden data." The README lists this as a limitation, but the
    mitigation is cheap.
  - **Fix:** Switch to LSB *matching* (when the target bit differs, randomly
    ±1 on the channel, clamping at 0/255), with the choice driven by the
    keystream. Keeps the ±1 visual invisibility while defeating the classic
    PoV detectors. (Full undetectability needs adaptive/matrix embedding —
    out of scope; note it.)

- [x] **M2 — Destructive, non-atomic file writes; clobbers input/existing files**
  - **Where:** `image.go:48-59` `SaveImage` (`os.Create` truncates in place);
    `main.go:170` reveal `-out` (`os.WriteFile`).
  - **Why:** A failure mid-encode leaves a truncated/corrupted output.
    `hide -in x.png -out x.png`, or writing over any existing file, happens
    silently — an easy way to destroy the only carrier or a prior secret.
  - **Fix:** Write to a temp file in the same directory, then `os.Rename`
    (atomic on POSIX). Refuse to overwrite an existing `-out` unless `-force`;
    refuse `-in == -out`. Apply the same temp+rename with mode `0600` to
    reveal `-out`.

- [x] **M3 — No upper bound / overflow guard on image dimensions**
  - **Where:** `stego.go:30`, `stego.go:57`, `stego.go:85`
    (`Dx()*Dy()*channelsPerPixel`).
  - **Why:** Related to H1 — even after fixing allocation, unbounded
    dimensions allow overflow and pathological work.
  - **Fix:** Validate dimensions against a configured maximum and compute the
    slot count in `int64` with an overflow check before use. (Fold into the
    H1 change.)

---

## LOW / HARDENING

- [x] **L1 — AEAD associated data unused**
  - **Where:** `crypto.go:88`, `crypto.go:102` (`Seal`/`Open(..., nil)`).
  - **Fix:** Pass the versioned header + salt (optionally the length) as AAD,
    so header/salt tampering surfaces as an authentication failure and the
    format version is cryptographically bound to the ciphertext.

- [x] **L2 — `-text-file` trailing-whitespace handling can silently corrupt a seed**
  - **Where:** `main.go:197` `bytes.TrimRight(data, "\n")` strips only `\n`; a
    CRLF file leaves a trailing `\r` inside the secret; intentional trailing
    spaces are altered.
  - **Fix:** Define and document exact semantics (e.g. strip a single trailing
    newline including `\r\n`, preserve everything else); optionally warn on
    ambiguous trailing whitespace.

- [x] **L3 — `-text` flag exposes the secret in shell history / process list**
  - **Where:** `main.go:58`.
  - **Fix:** For a wallet tool, remove it or gate it behind `-unsafe-text` /
    a build tag; keep `-text-file` and stdin as the supported paths.

- [x] **L4 — Seed confirmation uses a non-constant-time compare**
  - **Where:** `main.go:224` `bytes.Equal`. Low risk (local, same process),
    but use `crypto/subtle.ConstantTimeCompare` for posture consistency.

---

## Verified non-issues (checked, no change needed)

- Salt stored in the clear at a fixed slot — salts are not secret; acceptable.
- No keystream/nonce reuse across hides: a fresh random salt each `hide`
  yields a fresh `permKey` (permutation) and a fresh random 24-byte AEAD
  nonce. The fixed all-zero ChaCha20 nonce in `keystreamRand` is safe because
  `permKey` never repeats across secrets.
- Reserved salt region (slots 0..127) does not overlap the permuted payload
  region (`reserved = SaltSize*8`), so salt and payload never collide.
- `Decrypt` and `ExtractPayload` return a single unified `ErrWrongSeed` for
  wrong key / tampering / bad length — no oracle from distinct error strings.
- Capacity accounting is internally consistent (salt + length + nonce +
  ciphertext bits ≤ total slots).

---

## Suggested order of work

1. **H2** (versioned header) first — it's the foundation H3-params, H4, and
   L1 all build on.
2. **H1 + M3** together (rework `slotStream` to O(payload) + dimension bounds).
3. **H4** (raise + expose Argon2 params, persisted via H2).
4. **H3** (zeroization) and **M2** (atomic writes) — independent, do anytime.
5. **M1** (LSB matching).
6. **L1–L4** cleanups.

Add regression tests alongside each: large-image memory bound (H1),
version-mismatch rejection and old-image decode (H2), wipe-after-use (H3),
tamper-detection via AAD (L1), and a steganalysis smoke check (M1).
