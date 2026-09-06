# SPEC.md conformance vectors

Fixed artifacts for verifying an implementation of [`SPEC.md`](../SPEC.md),
format version 1 (`HDN1`).

## What they are

`vectors.json` describes eight vectors; each references a stego PNG in this
directory.

| Vector | What it pins |
|---|---|
| `01-basic` | ASCII secret, CLI default Argon2id parameters |
| `02-browser-params` | Browser defaults (time 6, 128 MiB) — a decoder using its *own* defaults instead of the header's fails here |
| `03-minimal-params` | Lowest permitted parameters (time 1, 1 lane, 16-byte Argon2 tag); proves `encKey`/`permKey` stay 32 bytes when `keyLen` is 16 |
| `04-padding-boundary` | A 64-byte secret, so padding adds a *full extra block* — a decoder that treats an aligned plaintext as unpadded fails here |
| `05-unicode` | Non-ASCII passphrase and secret, UTF-8, no normalization |
| `06-large-secret` | 1500 bytes, exercising a long permuted slot sequence |
| `07-wrong-passphrase` | `01-basic` with a passphrase one character short — must be rejected |
| `08-tampered-header` | `01-basic` with one bit of the stored Argon2 time flipped (3 → 2) — parses, parameters still valid, must still be rejected |

Each entry carries `passphraseHex` and `secretHex` alongside the UTF-8 forms;
**the hex is normative**, so no encoding ambiguity can creep in. `sha256` pins
the file, and `header` records the parameters a decoder should read, which lets
an implementation check its header parsing before attempting a full decode.

## How to use them

Vectors verify the **decode** path. Encoding is randomized — a fresh salt, a
fresh nonce, and random LSB-matching directions — so no two correct encoders
produce the same image, and a byte-comparison test would be meaningless. An
independent implementation proves itself by recovering `secretHex` from each
success vector and rejecting each failure vector. Encoders are verified by
round-tripping against a decoder already known to pass.

Failure vectors may fail at different internal stages: a wrong passphrase
yields a wrong permutation key, so the payload length read from the image is
garbage and is usually rejected before the AEAD is ever reached. Per SPEC.md
§10.1 all of these **MUST** be reported identically to the caller — a decoder
that distinguishes "bad length" from "authentication failed" leaks information
about a partially correct guess.

## Regenerating

```sh
go run ./spike/genvectors        # rewrites this directory
go run ./spike/specverify        # decodes every vector using SPEC.md alone, readably
go test -race ./spike/specdecoder/ ./internal/app/
```

Regenerate **only** when the format version changes. The vectors are fixed
artifacts; because encoding is randomized, re-running the generator produces
different but equally valid PNGs, so a gratuitous regeneration is pure diff
noise.

## Why two test suites

`spike/specdecoder` is deliberately a second, independent implementation written
from the specification text rather than from `internal/lib`. That is the point:
it checks that `SPEC.md` is *sufficient and correct*, not merely that the
implementation agrees with itself.

The two suites close a loop:

- A format change in `internal/lib` breaks `internal/app.TestSpecVectors`, because
  the committed vectors stop decoding.
- Regenerating the vectors fixes that and breaks `spike/specdecoder.TestSpecDecoder`
  instead, because the new vectors no longer match the specification.
- The only route back to green is to update `SPEC.md` and the spec-only decoder.

So the document cannot quietly fall behind the implementation: whichever side a
change starts on, something fails until both are updated deliberately — along
with the format version, per SPEC.md §13.

`spike/specdecoder` doubles as the reveal-only reference decoder for `SPEC.md` —
minimal dependencies and readable end to end, so a re-implementation has a worked
example to check itself against. `spike/specverify` is just a readable
command-line front end to it.
