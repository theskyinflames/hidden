# hidden

![Go Version](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)
![Status](https://img.shields.io/badge/status-active-brightgreen)
![Security](https://img.shields.io/badge/security-hardened-brightgreen)
![Crypto](https://img.shields.io/badge/crypto-Argon2id%20%2B%20XChaCha20--Poly1305-informational)

`hidden` hides an encrypted secret (e.g. a crypto wallet seed phrase) inside
the pixels of an ordinary photo. Give it a PNG or JPEG carrier image, the
secret text, and a seed (passphrase); it produces a PNG that looks
identical to the original but carries the encrypted secret in its
least-significant bits. The same seed is required to get the secret back
out.

## Why real steganography

It's not enough to just encrypt a secret well — if the encrypted output is
an obviously synthetic image (e.g. a grid of flat colors, one line per
word), anyone who sees it immediately knows it's "a data blob" worth
attacking, and metadata like the image's own dimensions can leak the
number and length of the hidden words.

`hidden` avoids that by embedding the secret into an actual photo you
supply, adjusting the R/G/B channels by at most 1 (in their least-significant
bit) — invisible to the eye — instead of generating a new image from scratch.
The output's dimensions come from your carrier photo, not from the secret's
length.

## How it works

**Encryption:**
1. Argon2id derives a master key from your seed and a random 16-byte salt.
   The defaults (time=3, memory=256 MiB, threads=4) sit well above RFC 9106's
   memory-constrained profile; `hide` can raise them with `-argon-memory` /
   `-argon-time` / `-argon-threads` and prints how long derivation took so you
   can tune it. The chosen parameters are stored in the image, so `reveal`
   reproduces the key without any flags.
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
   ChaCha20-keystream-seeded shuffle. Without the seed, an observer can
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

## Usage

```sh
make install   # installs the `hidden` binary
```

```sh
hidden hide   -in cover.png -out secret.png -text-file seed-phrase.txt
hidden reveal -in secret.png
```

The seed is always typed interactively (masked, confirmed twice on `hide`)
— it's never accepted as a flag or environment variable, so it can't leak
into shell history or `ps` output. The secret comes from `-text-file`. There's
also an inline `-text` flag for quick testing, but because it leaks the secret
into shell history and the process list it's refused unless you also pass
`-unsafe-text`.

Output is written atomically (temp file + rename), so a failure mid-write
never truncates or corrupts the destination. `hidden` refuses to write over
the input or any existing file unless you pass `-force`.

A PNG's size scales with its pixel count, and a secret needs far fewer pixels
than a full-resolution photo. `hide -max-dimension N` downscales the carrier
(preserving aspect ratio, so neither side exceeds N) *before* embedding, which
can shrink the output dramatically — e.g. a 1600×1200 carrier drops from ~2.9 MB
to ~0.2 MB at `-max-dimension 512`. Downscale too far and the carrier won't have
capacity for the secret (`hide` errors cleanly if so).

## Known limitations

The security remediation plan in [`SECURITY_TODO.md`](SECURITY_TODO.md) has been
fully implemented (bounded-memory decode, a versioned self-describing header,
tunable wallet-grade Argon2id, secret zeroization, LSB matching, atomic writes,
and AEAD-bound metadata). What remains are inherent trade-offs, not unfinished
work:

- LSB matching defeats the classic pairs-of-values detectors (chi-square, RS,
  sample-pair), but not more advanced adaptive/matrix-embedding steganalysis,
  which could still flag *that* a PNG likely carries a payload. The seed is
  still required to locate or read it.
- One secret per image; hiding a second overwrites the first.
- Capacity is bounded by carrier resolution: `hidden hide` reports the max
  size and errors out cleanly if the image is too small.
- Argon2id parameters are configurable and persisted per image, but tuning
  them to your hardware is manual: `hide` prints the derivation time, and you
  raise `-argon-memory` / `-argon-time` until it's as slow as you can tolerate.
  There's no automatic calibration.
- The seed, derived keys, and plaintext secret are held in `[]byte` and wiped
  after use, but this is best-effort: Go's GC can copy values around the heap,
  there's no `mlock` yet (so secrets may hit swap), and the runtime gives no
  volatile-write guarantee. It shrinks the exposure window rather than
  eliminating it.
