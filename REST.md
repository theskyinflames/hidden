# REST API — Security & Performance Considerations

Notes on exposing the two use cases (`hide` and `reveal`) over a REST API. This
is a design/considerations document, not an implementation — nothing here has
been built yet.

A REST API changes this tool's threat model more than almost any other feature
could, because the whole CLI design is built around the seed and secret **never
leaving a local process**. Putting them behind HTTP inverts that.

## First, the framing that dominates everything

In the CLI: the seed is typed on a TTY, kept in `[]byte`, wiped, and never
touches a network or a shared process. In a REST API, both the **passphrase**
(in) and, for reveal, the **plaintext wallet seed** (out) now travel over the
wire and sit in a server's memory, request buffers, TLS terminators, proxies,
and potentially logs. That's the crown jewels crossing a trust boundary.

So the first decision isn't technical, it's scope: **is this a localhost-only,
single-user companion service, or a networked/multi-tenant API?** For a
wallet-seed tool the strong default is the former (bind `127.0.0.1`,
authenticated, single user). A public multi-tenant seed API is something to
push back on hard.

## The sharpest issue: Argon2 cost becomes a DoS weapon

The CLI's Argon2id (256 MiB, ~1s) is a *feature* — brute-force resistance for
one interactive call. Over HTTP it's a **liability**: every request forces
**256 MiB + ~1s of CPU** on the server, and a **wrong seed still runs the full
derivation before failing**. So a trivial, cheap request costs the server
dearly — classic amplification. A handful of concurrent calls exhausts RAM/CPU.

This is the central tension: you can't lower the Argon2 cost without weakening
security, and you can't allow unbounded concurrency. You *must*:

- **Cap concurrent derivations** with a semaphore sized to
  `min(RAM_budget / 256 MiB, cores)` — e.g. a 4 GB / 4-core box tolerates only
  ~4–8 in flight. Beyond that: `429` or a small bounded queue with a timeout.
- **Rate-limit per client** (and globally). Note Argon2's derivation call is
  *not cancellable mid-flight*, so a disconnecting client still ties up a worker
  for the full ~1s — size the cap for that.

## Security checklist

- **Transport:** TLS 1.2+/1.3 mandatory, HSTS, no plaintext HTTP. Ideally mTLS
  if networked at all.
- **Auth:** an API token / mTLS; constant-time token comparison
  (`crypto/subtle`). An unauthenticated `/reveal` is an online
  passphrase-guessing oracle *and* a DoS surface.
- **Preserve the no-oracle property:** the CLI already returns one unified
  `ErrWrongSeed` for wrong-seed/tamper/bad-length. Keep that in HTTP — return a
  generic `400/401` with **no detail** about *why* decryption failed. Argon2
  dominates timing, which helps mask timing side channels.
- **Zeroization degrades — be honest about it.** Once the seed/secret arrive as
  an HTTP body parsed by the stdlib/JSON decoder, the runtime has already made
  copies you cannot wipe. Mitigate by reading the body as **raw bytes, never
  `string` fields**, wiping your own buffers, and never using JSON string fields
  for the seed — but residual copies remain. Document this limitation rather than
  pretend the CLI's wiping guarantees carry over.
- **Never log bodies, seeds, secrets, or image bytes.** This is the #1
  accidental leak. Redact aggressively; request-ID logging only.
- **Attacker-controlled images:** `http.MaxBytesReader` to cap upload size
  *before* buffering; keep the existing `MaxPixels`/overflow guards (now more
  important); reject on content-type/format; beware decompression bombs. Prefer
  multipart/raw body over base64-in-JSON (base64 inflates 33% and forces full
  buffering).
- **No server-side persistence.** Process in-request, return, drop. Don't store
  seeds, secrets, or outputs. If you must store the stego image, encrypt at rest
  with retention limits.
- **CSRF / browser:** if ever browser-facing, `http.CrossOriginProtection`
  (Go 1.25+) for the state-changing `hide`. Better: don't make a seed API
  browser-facing.
- **The scariest flow:** reveal returns the **decrypted seed in the HTTP
  response**. TLS protects the wire, but the server, its logs, and any
  intermediary touch it. Treat this as the highest-risk path.

## Performance

- **Latency floor ≈ 1s** per call (Argon2) — this is not a low-latency API; set
  client/server timeouts accordingly (don't let clients retry aggressively —
  retries amplify the DoS).
- **Explicit `http.Server` timeouts** (`ReadTimeout`/`WriteTimeout`/
  `IdleTimeout`) + per-request `context` deadline — never
  `http.ListenAndServe`.
- **Memory/GC:** the 256 MiB Argon2 buffer allocated+freed per call plus large
  decoded images churn the heap. Watch RSS; the concurrency cap is your real
  memory guard.
- **Scaling is CPU/RAM-bound, not I/O-bound** — horizontal scaling multiplies
  cost linearly, and more instances = more places seeds transit.

## The good news: architecture fits cleanly

The CQS refactor pays off here — the HTTP layer is just **another adapter
alongside `cmd/hidden`**, reusing `app.HideHandler` / `app.RevealHandler`. The
handler parses/validates → builds the same `HideCommand`/`RevealQuery` →
renders. All the web-specific concerns (auth, rate limit, concurrency semaphore,
body limits, timeouts, security headers, panic recovery) live in **middleware**,
keeping the handler thin — mirroring how the CLI adapter works. The
semaphore/rate-limit can be done dependency-free (a buffered-channel semaphore +
`golang.org/x/time/rate` or hand-rolled), staying true to the lean ethos.

## Recommendation

1. **Default to localhost-only, authenticated, single-user** — a local
   companion service, not a public API.
2. If it must be networked: mandatory TLS/mTLS, auth, strict concurrency + rate
   limits, zero sensitive logging, no persistence.
3. Treat **Argon2-as-DoS** and **reveal-output-over-wire** as the two defining
   risks and design around them first.
4. Document honestly that the API **weakens the zeroization/no-network
   guarantees** the CLI provides.

A concrete first step would be a `cmd/hidden-server` (or `internal/httpapi`)
with `POST /hide` and `POST /reveal` reusing the `app` handlers, plus the
middleware stack (auth, `MaxBytesReader`, concurrency semaphore, rate limiter,
timeouts, security headers) wired to sane localhost defaults.
