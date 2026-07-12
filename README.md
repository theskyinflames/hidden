# hidden

![Go Version](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)
![Status](https://img.shields.io/badge/status-proof--of--concept-yellow)
![Crypto](https://img.shields.io/badge/crypto-Argon2id%20%2B%20XChaCha20--Poly1305-informational)

`hidden` hides an encrypted secret (e.g. a crypto wallet seed phrase) inside
the pixels of an ordinary photo. Give it a PNG or JPEG carrier image, the
secret text, and a seed (passphrase); it produces a PNG that looks
identical to the original but carries the encrypted secret in its
least-significant bits. The same seed is required to get the secret back
out.

## Why not [word2png](https://github.com/theskyinflames/word2png)?

word2png already does the encryption well (AES-256-GCM with an Argon2id-derived
key), but the "hiding" part isn't real steganography: it renders a brand-new
image where each line of pixels is a word, using a small fixed color
palette. The result is visibly "a data blob" to anyone who looks at it, and
the image's own dimensions leak the number and length of the hidden words.

`hidden` fixes that by embedding the secret into an actual photo you supply,
changing only the least-significant bit of the R/G/B channels — invisible to
the eye — instead of generating a new image. The output's dimensions come
from your carrier photo, not from the secret's length.

## How it works

**Encryption:**
1. Argon2id (RFC 9106, time=3, memory=64 MiB, threads=4) derives a master
   key from your seed and a random 16-byte salt.
2. HKDF splits the master key into two independent 32-byte keys: one for
   encryption, one for choosing where in the image to hide data. Neither
   key can be derived from the other.
3. The secret is padded to a multiple of 64 bytes (so ciphertext length
   doesn't reveal the exact secret length) and sealed with
   XChaCha20-Poly1305, using a random 24-byte nonce. The extended nonce
   makes nonce reuse practically impossible even across many encryptions
   with the same key — a real limitation of AES-GCM's 96-bit nonce that
   this avoids entirely.

**Hiding:**
1. The salt is written to a fixed location in the image (it doesn't need
   to be secret — salts never do).
2. The nonce and ciphertext are scattered across the image's remaining
   pixels in an order derived from the permutation key, using a
   ChaCha20-keystream-seeded shuffle. Without the seed, an observer can
   tell the image came from this tool (because of the fixed salt slot) but
   not where the actual secret lives in the pixel grid.
3. Only 1 bit per R/G/B channel is touched (alpha is left alone), so a
   typical hide flips ~1% of pixels by exactly 1 in one channel — invisible
   to the eye, verified during development against real test images.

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
into shell history or `ps` output. Secret text can come from `-text-file`
or, for quick testing only, `-text` (flagged in `--help` as visible in
shell history).

## Known limitations (this is a POC)

- No defense against statistical steganalysis (e.g. chi-square LSB tests)
  that could reveal *that* a PNG produced by this tool likely carries a
  payload, only against locating or reading it without the seed.
- One secret per image; hiding a second overwrites the first.
- Capacity is bounded by carrier resolution: `hidden hide` reports the max
  size and errors out cleanly if the image is too small.
- Argon2id parameters are fixed; making them configurable (and tuning them
  to the deployment hardware) would be worthwhile before any production use.
