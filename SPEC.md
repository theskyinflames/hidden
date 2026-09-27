# `hddn` image format specification

**Format version:** 1 (`HDN1`)
**Document status:** Draft
**Normative language:** English (this document governs; translations are informative)

This document specifies the on-image format produced by `hddn` — how an
encrypted secret is laid out inside the pixels of a PNG. It is complete enough
to write an independent decoder without reference to the `hddn` source code.

Its purpose is durability: a carrier image must remain decodable by anyone
holding the passphrase, indefinitely, without depending on the continued
existence of this project. A secret hidden today should still come back out in
ten years, even if this repository is gone — which is only true if the format is
written down well enough for a stranger to re-implement, and if every future
version of the tool keeps reading every past format version. That
backwards-compatibility commitment is why the header stores the exact Argon2
parameters an image was made with (§4) rather than assuming the current
defaults.

The conformance vectors in `spec-vectors/` and the independent decoder in
`spike/specdecoder/` exist to keep this document honest: the decoder is written
from this text alone and shares no code with the implementation, so if the two
drift apart, the test suite fails.

The key words **MUST**, **MUST NOT**, **SHOULD**, and **MAY** are to be
interpreted as described in RFC 2119.

---

## 1. Conventions

- All multi-byte integers are **big-endian**.
- Bits within a byte are processed **most-significant first**.
- Byte offsets and slot indices are **zero-based**.
- `‖` denotes concatenation.
- Sizes are in bytes unless stated otherwise.

## 2. Container

A `hddn` image is an **8-bit-per-channel RGBA PNG**. Encoders **MUST** emit
PNG; lossy formats destroy the least-significant bits that carry the payload.

Decoders **MUST** interpret the image as non-premultiplied 8-bit RGBA (NRGBA)
with the origin at `(0, 0)`, pixels in raster order — left to right, top to
bottom. A decoder reading a format whose pixels are premultiplied or of a
different bit depth **MUST** convert to 8-bit NRGBA before applying this
specification.

An encoder **MAY** accept PNG or JPEG as the *carrier* input, since the carrier
is re-encoded as PNG on output.

The **alpha channel carries no data** and **MUST NOT** be modified by an
encoder or read by a decoder.

> *Informative:* the reference implementation refuses carriers exceeding
> 100 000 000 pixels. This is a resource-exhaustion guard, not a format limit;
> other implementations may choose a different bound.

## 3. Bit slots

The payload is carried in the least-significant bits of the R, G and B channels.
Each such bit is a **slot**.

For an image of `width × height` pixels:

```
totalSlots = width × height × 3
```

Slot `k` (`0 ≤ k < totalSlots`) addresses:

```
pixel index   = k / 3        (integer division, raster order)
channel index = k mod 3      (0 = R, 1 = G, 2 = B)
```

Equivalently, in a tightly packed NRGBA buffer of 4 bytes per pixel, slot `k`
is the low bit of byte offset `(k / 3) × 4 + (k mod 3)`.

**Reading a slot** is always: take the low bit of the addressed channel.

**Writing a slot** uses *LSB matching*, specified in §8.1.

Bytes are written to and read from a sequence of slots most-significant bit
first: the first slot of a byte carries bit 7, the eighth carries bit 0.

## 4. Fixed region

Slots `0 … 255` — the first 256 slots in raster order — hold 32 bytes written
**sequentially**, with no permutation and no key. This region is readable by
any party holding the image.

| Offset | Size | Field |
|---|---|---|
| 0 | 32 | Header (§4.1) ‖ Salt (§4.2) |

### 4.1 Header (16 bytes)

| Offset | Size | Field | Value |
|---|---|---|---|
| 0 | 4 | Magic | ASCII `HDN1` = `0x48 0x44 0x4E 0x31` |
| 4 | 1 | Format version | `0x01` |
| 5 | 1 | KDF identifier | `0x01` = Argon2id |
| 6 | 4 | Argon2 time (passes) | uint32 BE |
| 10 | 4 | Argon2 memory (KiB) | uint32 BE |
| 14 | 1 | Argon2 parallelism (lanes) | uint8 |
| 15 | 1 | Derived master key length (bytes) | uint8 |

The KDF parameters are stored per image so that changing an implementation's
*defaults* never renders an existing image undecodable: a decoder **MUST**
derive keys using the parameters read from the image, never its own defaults.

Decoders **MUST** reject an image whose magic does not match (`ErrUnknownFormat`
in the reference implementation), and **MUST** reject a version or KDF
identifier they do not implement rather than attempting a decode.

Decoders **MUST** reject parameters outside these bounds:

| Parameter | Constraint |
|---|---|
| time | `≥ 1` |
| parallelism | `≥ 1` |
| memory | `≥ 8 × parallelism` KiB |
| key length | `≥ 16` |

### 4.2 Salt (16 bytes)

A 16-byte salt, immediately following the header at offsets 16–31 of the fixed
region. Encoders **MUST** generate it from a cryptographically secure random
source, fresh for every image.

The salt is not secret. Its presence at a fixed location, together with the
magic, means an observer can determine that an image was produced by this tool.
It does **not** reveal where the payload lies, nor anything about the secret.

## 5. Key derivation

Let `P` be the passphrase as a byte string (UTF-8, no normalization applied, no
terminator) and `S` the 16-byte salt.

**Step 1 — Argon2id.**

```
master = Argon2id(password = P,
                  salt     = S,
                  time     = header.time,
                  memory   = header.memory,       // KiB
                  lanes    = header.parallelism,
                  tagLen   = header.keyLength)
```

**Step 2 — HKDF-SHA-256.** Two independent keys are extracted from `master`,
each exactly 32 bytes:

```
encKey  = HKDF-SHA256(ikm = master, salt = <none>, info = "hidden-v1-enc",  L = 32)
permKey = HKDF-SHA256(ikm = master, salt = <none>, info = "hidden-v1-perm", L = 32)
```

The info strings carry the project's original name, `hidden`. They are part of
format version 1 and are not affected by the project's rename to `hddn`.

`info` strings are the ASCII byte sequences shown, without a terminating NUL.

`salt = <none>` means the HKDF-Extract salt is **absent**, which per RFC 5869
§2.2 is equivalent to a salt of `HashLen` zero bytes — 32 zero bytes for
SHA-256. Implementations **MUST** follow this, not substitute the Argon2 salt.

Both output keys are 32 bytes regardless of `header.keyLength`, which governs
only the Argon2 tag length.

Neither key is derivable from the other; recovering one gives no advantage
against the other.

## 6. Payload encryption

The plaintext secret is padded, then sealed.

### 6.1 Padding

The plaintext is padded to a multiple of **64 bytes** using PKCS#7-style
padding, which **always adds at least one byte**:

```
padLen = 64 − (len(plaintext) mod 64)          // 1 … 64
padded = plaintext ‖ (padLen repeated padLen times)
```

When the plaintext is already a multiple of 64, a full 64-byte block is added.
Padding conceals the secret's exact length, which would otherwise be visible in
the ciphertext length.

Decoders **MUST** validate on unpadding that: the padded length is non-zero and
a multiple of 64; `1 ≤ padLen ≤ 64`; `padLen ≤ len(padded)`; and every one of
the final `padLen` bytes equals `padLen`. Any failure **MUST** be reported as an
authentication failure indistinguishable from a wrong passphrase (§10).

### 6.2 AEAD

```
nonce      = 24 random bytes (CSPRNG, fresh per image)
aad        = header (16 bytes, §4.1) ‖ salt (16 bytes, §4.2)
ciphertext = XChaCha20-Poly1305-Seal(key = encKey,
                                     nonce = nonce,
                                     plaintext = padded,
                                     associatedData = aad)
```

`len(ciphertext) = len(padded) + 16`, the trailing 16 bytes being the Poly1305
tag.

The associated data is byte-identical to the 32 bytes of the fixed region. This
binds the cleartext header and salt to the ciphertext: tampering with the stored
format version, KDF parameters, or salt causes authentication to fail rather
than a silent derivation of a wrong key.

The 192-bit XChaCha20 nonce makes nonce reuse under a repeated key negligible,
which a 96-bit nonce would not.

## 7. Payload placement

The payload is:

```
payload = length ‖ nonce ‖ ciphertext
```

| Field | Size | Value |
|---|---|---|
| length | 4 | uint32 BE, `len(ciphertext)` |
| nonce | 24 | the XChaCha20-Poly1305 nonce (§6.2) |
| ciphertext | `length` | the sealed padded secret |

Its bits are written to slots drawn from a **keyed pseudo-random,
non-repeating** sequence over `[256, totalSlots)` — the slots after the fixed
region. Without `permKey` the payload's location is unknown.

### 7.1 Slot sequence

Let `reserved = 256` and `n = totalSlots − reserved`. Implementations **MUST**
reject `n ≤ 0` and `n > 2³²−1`.

A ChaCha20 keystream is initialized as:

```
key     = permKey (32 bytes)
nonce   = 12 zero bytes
counter = 0
```

Using an all-zero nonce is sound here because `permKey` is itself derived from a
fresh per-image salt, so no keystream is ever reused across two images.

`nextUint32()` returns the next 4 keystream bytes interpreted as a **big-endian**
uint32. Keystream bytes are consumed strictly in order and never skipped.

Uniform reduction into `[0, n)` uses rejection sampling to avoid modulo bias:

```
limit = 2³² − (2³² mod n)
loop:
    v = nextUint32()
    if v < limit: return v mod n
    // otherwise draw again
```

The slot sequence is then generated by rejection over already-used slots:

```
used = {}
nextSlot():
    loop:
        slot = reserved + uniform(n)
        if slot ∉ used:
            used = used ∪ {slot}
            return slot
        // otherwise draw again
```

A decoder **MUST** reproduce this sequence exactly — including consuming a
keystream draw for every rejected sample — or it will desynchronize.

### 7.2 Write order

`length`, then `nonce`, then `ciphertext` are consumed as one continuous bit
stream over successive `nextSlot()` values: 32 slots for the length, then 192
for the nonce, then `8 × length`. The stream is **not** reset between fields.

## 8. Encoding procedure

An encoder **MUST**:

1. Decode the carrier and convert it to 8-bit NRGBA at origin `(0,0)`.
   Optionally downscale (§11).
2. Verify capacity (§9). If the secret does not fit, fail.
3. Generate a fresh 16-byte salt.
4. Build the header from the format version, KDF identifier and the Argon2
   parameters actually used.
5. Derive `encKey` and `permKey` (§5).
6. Pad and seal the secret (§6), producing `nonce` and `ciphertext`.
7. Write `header ‖ salt` sequentially into slots `0 … 255` (§4).
8. Write `length ‖ nonce ‖ ciphertext` into the permuted slot sequence (§7).
9. Encode the result as PNG.

### 8.1 Writing a slot: LSB matching

To write bit `b` into a channel value `v`:

```
if (v AND 1) == b:  leave v unchanged
else if v == 0:     v ← 1
else if v == 255:   v ← 254
else:               v ← v + 1 or v − 1, chosen uniformly at random
```

Because `v` and `v ± 1` differ in parity, this always lands the low bit on `b`
while changing the channel by at most 1.

This is *matching*, not *replacement*. Replacement pins values into fixed
even/odd pairs, which chi-square, RS and sample-pair steganalysis detect;
matching does not. The ±1 direction carries no information and is **not**
derived from any key — a decoder never needs to reproduce it, and an encoder
**MAY** use any cryptographically secure random source for it.

Encoders **SHOULD** use a random direction rather than a fixed one; a fixed
direction reintroduces the statistical bias that matching exists to avoid.

## 9. Capacity

```
reservedBits = 256                     // fixed region
             + (4 + 24) × 8            // length + nonce
             = 480

availableBits = totalSlots − reservedBits
capacity      = ⌊ availableBits / 8 ⌋   // max ciphertext bytes
```

If `availableBits ≤ 0`, capacity is zero.

The largest plaintext secret that fits, accounting for padding (§6.1) and the
16-byte tag:

```
usable = capacity − 16
maxSecret = 0                                  if usable < 64
          = ⌊usable / 64⌋ × 64 − 1             otherwise
```

## 10. Decoding procedure

A decoder **MUST**:

1. Decode the PNG and convert it to 8-bit NRGBA at origin `(0,0)`.
2. If `totalSlots < 256`, reject as not a `hddn` image.
3. Read 32 bytes sequentially from slots `0 … 255`.
4. Parse and validate the header (§4.1): magic, version, KDF identifier,
   parameter bounds. Reject on failure, distinguishing "not ours" from
   "ours but unsupported version".
5. Take the following 16 bytes as the salt.
6. Derive `encKey` and `permKey` using the parameters read from the header (§5).
7. Initialize the slot sequence with `permKey` and `reserved = 256` (§7.1).
8. Read 4 bytes → `length`. Reject if `length == 0` or `length > capacity`.
9. Read 24 bytes → `nonce`.
10. Read `length` bytes → `ciphertext`.
11. Recompute `aad` as `header ‖ salt`, re-serializing the header from the
    parsed fields.
12. Open the AEAD. On failure, reject.
13. Unpad (§6.1). On failure, reject.

### 10.1 Error reporting

Steps 8–13 **MUST** report a single, undifferentiated failure. A wrong
passphrase, a tampered header, a corrupted payload and invalid padding are all
indistinguishable to the caller. Reporting them separately would let an attacker
confirm a partially correct guess or probe the format.

Steps 2–4 **MAY** report distinctly, since the header is public.

## 11. Informative notes

**Downscaling.** An encoder may downscale the carrier before embedding, which
reduces capacity but also file size. This is an encoder-side convenience,
outside this specification; the format sees only the final pixel grid.

**Default parameters.** Defaults are implementation choices, not part of the
format — the header carries what was actually used. For reference, the current
implementation defaults to `time = 3, memory = 256 MiB, lanes = 4, keyLen = 32`
in the CLI, and `time = 6, memory = 128 MiB` in the browser build, where peak
memory matters more. Images produced by either decode with both.

**What an observer learns without the passphrase.** That the image was produced
by this tool (fixed magic and salt), the KDF parameters, and an upper bound on
the secret's size from the image dimensions. Not the payload's location, its
length, or its content.

## 12. Test vectors

Conformance vectors live in [`spec-vectors/`](spec-vectors/), described by
`vectors.json`. They pin header serialization and parsing, the HKDF info
strings, the slot sequence, padding at the block boundary, and the AEAD
associated data.

Because encoding is randomized (salt, nonce, and LSB-matching directions), the
vectors verify the **decode** path: an independent implementation proves itself
by recovering each expected secret from the supplied stego PNG, and by rejecting
the failure vectors. Encoders are verified by round-tripping against a decoder
known to pass.

The set covers the CLI and browser parameter profiles, the minimum permitted
parameters, a secret whose length is exactly one padding block, non-ASCII
passphrase and secret, a 1500-byte payload, a wrong passphrase, and a tampered
header. Passphrases and secrets are given in hex as well as UTF-8; **the hex is
normative.**

An implementation that passes all of them has demonstrated, at minimum, that it
reads parameters from the header rather than assuming defaults, pads correctly
on the aligned case, and reproduces the keyed slot sequence exactly.

## 13. Compatibility commitment

The format version in the header exists so that this can be promised: **every
future release will decode every image produced by every past format version.**
A change that alters the layout, KDF, cipher, or slot sequence **MUST** increment
the format version and **MUST NOT** repurpose an existing version number.

## Appendix A — Constants

| Name | Value |
|---|---|
| Magic | `HDN1` (`0x48444E31`) |
| Format version | 1 |
| KDF identifier (Argon2id) | 1 |
| Header size | 16 bytes |
| Salt size | 16 bytes |
| Fixed region | 32 bytes = 256 slots |
| Length field | 4 bytes, uint32 BE |
| Nonce size | 24 bytes (XChaCha20-Poly1305) |
| AEAD tag size | 16 bytes (Poly1305) |
| Padding block | 64 bytes |
| Derived key size | 32 bytes each (`encKey`, `permKey`) |
| HKDF hash | SHA-256 |
| HKDF info (encryption) | `hidden-v1-enc` |
| HKDF info (permutation) | `hidden-v1-perm` |
| Permutation cipher | ChaCha20, 12-byte zero nonce, counter 0 |
| Channels per pixel used | 3 (R, G, B; alpha untouched) |
| Reserved bits | 480 |

## Appendix B — Referenced standards

- RFC 2119 — key words for requirement levels
- RFC 5869 — HKDF
- RFC 8439 — ChaCha20 and Poly1305
- RFC 9106 — Argon2
- XChaCha20-Poly1305 — `draft-irtf-cfrg-xchacha`
- ISO/IEC 15948 — PNG
