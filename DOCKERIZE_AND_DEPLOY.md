# Dockerize & Deploy Plan

How the browser app gets from a clean checkout to a public URL: a small Go
static server, a two-stage image with no shell and no toolchain, and — for the
deploy itself — a static host fed by `make dist`.

The site is static and has no backend — a CDN would serve it. The reason to
write a server anyway is **response headers**. A `<meta>` CSP silently ignores
`frame-ancestors`, so a page with a passphrase field hosted on GitHub Pages has
no clickjacking defence, and no free static tier will serve brotli-11
precompressed bytes.

Both halves of that turned out to be worth revisiting. GitHub Pages cannot send
headers at all, but **Cloudflare Pages and Netlify can**, through a `_headers`
file — so the clickjacking argument selects against one host, not against every
static host. What the container still wins is brotli-11: about 200 KB on a cold
visit, once, on an asset that revalidates thereafter.

That is not worth an uncapped billing relationship on a hobby project, so **the
deploy is static and the container stays**. `make dist` assembles the site;
`make image` still builds the image, `make serve` still runs the server
locally, and the header policy has exactly one definition feeding both.

## Architecture

```
repo @ main                            no build outputs committed;
    │                                  web/hddn.wasm stays gitignored
    ├───────────────────────────┬───────────────────────────────────
    │  make dist                │  docker build
    ▼                           ▼
make wasm                   build stage · golang:1.26-bookworm
  GOOS=js GOARCH=wasm           ├ GOOS=js GOARCH=wasm  → web/hddn.wasm
  cp $GOROOT/lib/wasm/…         ├ cp $GOROOT/lib/wasm/… → wasm_exec.js
    │                           ├ CGO_ENABLED=0        → /out/hddn-web
    ▼                           └ brotli -q 11/gzip -9 → *.br *.gz
hddn-web -dist                  │  COPY — binary + 10 allowlisted assets
  10 allowlisted assets         ▼
  _headers  ← generated     runtime image · distroless/static:nonroot
    │         from the same     no shell · no toolchain · uid 65532
    │         setSecurityHeaders                        · read-only
    ▼                           │  push — GHCR (public artifact)
static host · Cloudflare Pages  ▼
  managed TLS · cannot bill   a container runtime, if ever needed
    │  HTTPS — 10 files + _headers   (Cloud Run, Railway, Render …)
    │  ~1 MB, host-compressed   │  HTTPS — 10 files, 865 KB brotli-11
    ▼                           ▼
──────────────────────── trust boundary ────────────────────────
browser tab
    Argon2id · HKDF · XChaCha20-Poly1305 execute here
    the passphrase, the secret and the image never leave the page
```

Everything security-critical happens below the boundary, and this is why the
choice of host is a cost decision rather than a security one. Whatever serves
the bytes is a byte pipe: it can serve a bad `hddn.wasm`, but it cannot read
a passphrase, because it never receives one. The one thing either path can do
is serve a modified module — which is what makes publishing the module's build
hash worth more than it was before, on a host whose build step nobody outside
the project can inspect.

**`cmd/hddn-web` must not import `internal/lib` or `internal/app`.** It is a
file server on the standard library alone. That keeps the small-dependency
claim in [README.md](README.md) true, and it draws a sharp line for anyone
reviewing the deployment: compromising the running container cannot weaken the
cryptography, because none is there to weaken. The one thing a compromised
server *can* do is serve a modified WASM module — which is why publishing the
module's build hash is worth more once the site is containerized than it was
before.

## Decisions

| | |
|---|---|
| Server | `cmd/hddn-web`, standard library only |
| Assets | served from a directory copied into the image, not embedded |
| Base image | `gcr.io/distroless/static-debian12:nonroot` |
| Deploy target | A static host (Cloudflare Pages), fed by `make dist` |
| Deploy artifact | 10 allowlisted assets + a generated `_headers` file |
| Container | Kept for local development, portability and as a build artifact |
| Port | `-port` flag › `$PORT` env › `8080` |
| Registry | GHCR for the public image; Artifact Registry only if the container is ever deployed |
| CI auth | Cloudflare API token scoped to *Pages: Edit* for the static deploy; Workload Identity Federation, no long-lived key, if the container is ever deployed |

## The server

### Port configuration

Three sources, highest precedence first:

| Source | Form | Wins when |
|---|---|---|
| Flag | `-port 9000` | Always, if passed. Local development, and overriding a platform default. |
| Environment | `PORT=8080` | No flag given. The contract Cloud Run, Fly and App Runner all expect. |
| Default | `8080` | Neither given. Above 1024, so the container never needs `CAP_NET_BIND_SERVICE`. |

Bind `0.0.0.0`, not `localhost` — a container listening on loopback accepts
nothing from outside and is the classic first-deploy failure. Validate the port
is in 1–65535 and fail loudly at startup rather than binding something
surprising, and log which source the value came from so a misconfigured deploy
is one log line to diagnose.

### Response headers

The reason for writing a server rather than reaching for a static host.
Applied to every response:

| Header | Value | Why |
|---|---|---|
| `Content-Security-Policy` | `default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; connect-src 'self'; img-src 'self' blob: data:; style-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'` | `'wasm-unsafe-eval'` is mandatory or WebAssembly never compiles; `worker-src` is mandatory or the worker never starts. `frame-ancestors` is the one a meta tag cannot deliver. |
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` | Gate behind a flag — sending HSTS over plain HTTP during local development poisons your own browser for that host. |
| `X-Content-Type-Options` | `nosniff` | Stops a browser second-guessing `application/wasm`. |
| `Referrer-Policy` | `no-referrer` | Already in the page's meta tag; as a header it covers non-document responses too. |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=(), usb=(), payment=()` | The app needs none of them. |
| `Cross-Origin-Opener-Policy` | `same-origin` | Everything is same-origin already, so nothing breaks. |

### Precompressed assets

Brotli at quality 11 is far too slow to run per request, which is why
general-purpose hosts do not offer it. Compressing once at build time and
serving the result is strictly better, and it needs **no Go brotli
dependency** — the build stage runs the `brotli` CLI and the server picks a
file.

Measured from `make dist` output, brotli q11 applied per file, so these are
the bytes the site serves. `make wasm` once produced a larger module than the
image's, because only the Dockerfile passed `-trimpath -ldflags="-s -w"`; both
paths now share `RELEASE_FLAGS` from the [`Makefile`](Makefile), so a `dist`
module and an image module differ only by the Go toolchain that built them —
the Dockerfile pins golang:1.26, and a newer local toolchain will not match
these to the byte. The module row below came from a go1.27 build and is
therefore ~127 KB above what CI ships; every other row is toolchain-independent.

| Asset | Raw | Brotli q11 |
|---|---:|---:|
| `hddn.wasm` | 3,966,146 | 836,599 |
| `spec.html` | 21,438 | 6,372 |
| `app.js` | 20,033 | 5,636 |
| `i18n.js` | 19,546 | 5,397 |
| `wasm_exec.js` | 16,992 | 3,753 |
| `index.html` | 10,241 | 2,265 |
| `styles.css` | 8,581 | 2,232 |
| `hddn.js` | 3,491 | 1,291 |
| `hddn.worker.js` | 2,715 | 1,075 |
| `about.html` | 957 | 421 |
| **Total** | **4,070,140** | **865,041** |

A cold visitor pays **865 KB** instead of 4.07 MB — a 4.7× reduction, and the
WASM module is 97% of it. The two document fragments add 7 KB compressed
between them, and only for visitors who open those tabs: app.js fetches each on
first use rather than inlining it into the page everyone loads.

Two rules the negotiation must follow: derive
`Content-Type` from the *original* extension, not from `.br`, and always send
`Vary: Accept-Encoding` or a cache will hand a brotli body to a client that
cannot read it.

### Caching

The assets are not fingerprinted — `hddn.worker.js` hardcodes
`fetch("./hddn.wasm")`, so renaming files means rewriting references. Not
worth it. Use a strong `ETag` (the content hash, computed once at startup) with
`Cache-Control: no-cache`. Repeat visitors then pay one conditional request and
get a 304 on the 4 MB module — correct immediately, and never serves a stale
WASM after a deploy.

### Also on the server

- `/healthz` → 200. Container runtimes want a liveness target that is not the app.
- Serve only the 10-file allowlist; 404 everything else. No directory listings,
  no path traversal surface.
- Explicit `ReadHeaderTimeout` and read/write timeouts. Go's zero-value
  `http.Server` has none, and an exposed listener with no timeouts is a
  slowloris target.
- Graceful shutdown on `SIGTERM` — Cloud Run sends it before killing the instance.

## The static path

`make dist` runs `cmd/hddn-web -dist`, which loads the site exactly as the
server does and then writes it to a directory instead of to a response:

```
make dist                    →  dist/
    ├ the 10 allowlisted assets, identity-encoded
    ├ _headers                   the response-header rules, generated
    └ 404.html                   or the host serves index.html for everything
```

Three properties are worth stating, because each is a failure this avoids:

- **The allowlist is not copied.** `-dist` writes `assetNames` from
  [`site.go`](cmd/hddn-web/site.go), the same list `newSite` refuses to start
  without and the same list the `Dockerfile` copies. `web/README.md` and
  `web/smoke.html` cannot reach a host that would serve them, and a missing
  build output fails the build rather than publishing a site that half works.
- **`_headers` is generated, not written.** `headersFile` calls
  `setSecurityHeaders` — the function that serves the headers — so a header
  added to the server appears in the next build's output. A hand-maintained
  copy would drift silently, and only a deployed site would say so.
  `TestDistHeadersMatchWhatTheServerSends` compares the file against a real
  served response and fails if they disagree.
- **Nothing is precompressed.** A static host compresses on the fly and never
  looks for `.br`/`.gz` siblings, so shipping them would publish bytes nobody
  requests. This is the one capability the static path gives up; see
  *Precompressed assets* above for what it costs.

- **A `404.html` is mandatory, not decoration.** With no such file Cloudflare
  Pages treats the site as a single-page app and answers *every* unmatched
  path with `index.html` and a **200** — `/README.md`, `/_headers` and any typo
  all return the app, and nothing 404s. Nothing is disclosed (the bytes are
  `index.html`, not the requested file), but the "serve the allowlist, 404
  everything else" property under *Also on the server* is simply untrue without
  it. The server needs no equivalent: `http.NotFound` is already its default.
  Found by curling the first preview deployment, which is the only place it
  shows — `wrangler pages dev` and the Go tests both pass without it.

Differences from the served configuration, all deliberate:
`Strict-Transport-Security` is unconditional in `_headers` (the `-hsts` flag
exists so a developer's browser is not pinned to HTTPS for `localhost`, and a
static host is TLS-only); `/healthz` has no equivalent (there is no instance to
probe); and the 404 page is English-only, where the app is localised through
`i18n.js`.

## The image

See [`Dockerfile`](Dockerfile) — this section explains the choices rather than
repeating the file, so the two cannot drift.

Two stages. The builder has the Go toolchain and the brotli CLI; the runtime
has neither, nor a shell, nor a package manager. Three details carry weight:

- **The WASM module and `wasm_exec.js` are produced in the same stage.** The
  loader must come from the toolchain that compiled the module, and building
  both from one image is what guarantees it.
- **The published assets are copied by allowlist**, not by copying `web/` and
  deleting afterwards. `web/README.md` and `web/smoke.html` live in that
  directory, and an allowlist fails safe where a deletion does not. The list is
  the same one `cmd/hddn-web` refuses to start without, and a unit test holds
  the two together.
- **`set -eu` in that step**, because the commands are chained with `;` and
  Docker only checks the exit status of the last one — without it a failed copy
  would produce a half-populated site and a green build.

A `.dockerignore` covering `.git`, `bin/`, `web/hddn.wasm`,
`web/wasm_exec.js` and `web/smoke.html` keeps the build context small and stops
a stale local build output shadowing the one the stage just produced.

### Runtime posture

- `distroless/static` — no shell means no interactive foothold after an RCE,
  and the CVE surface is a fraction of `alpine` or `nginx`.
- `nonroot` (uid 65532), read-only root filesystem, all capabilities dropped.
  The process writes nothing.
- Image size **15.2 MB**, built and measured: a 6.18 MB static binary,
  5.85 MB of assets (3.91 MB raw + 0.83 MB brotli + 1.10 MB gzip) and a
  3.19 MB distroless base. The pre-build estimate was ~15 MB.
- Both base images are pinned by digest. Re-pin with
  `podman image inspect <image> --format '{{index .RepoDigests 0}}'` after
  pulling a new tag; the pinned `golang:1.26-bookworm` is go1.26.8, which
  satisfies the `go 1.26.5` in `go.mod`.

### Local development

Day to day you do not need a container at all:

```sh
make serve            # builds the WASM module and doc tabs, then serves web/ on :8000
make serve PORT=9000  # or on any other port
make dist             # assembles the deployable static site in dist/
make dist DIST=out    # or into any other directory
```

`make serve` serves the real site with the real headers; `make dist` writes
what a static host would publish. The two agree by construction, and
`hddn-web -dir dist` serves the assembled output as a check that it is
complete.

For the image itself, install `podman` — rootless by default, no daemon, and
`podman build` / `podman run` are drop-in for the Docker commands.

## Where to run it

The deciding question for a hobby project is not price per gigabyte. It is
whether the platform can **stop** rather than bill when something unexpected
happens, because the downside is not symmetrical: a site that 429s during a
traffic spike costs nothing and recovers by itself, while a site that stays up
can cost a month's rent. For a business the trade runs the other way.

| Target | Shape | Free? | Can it hard-stop? |
|---|---|---|---|
| **Cloudflare Pages** (chosen) | Static | Yes, unmetered assets | **Yes** — free plan has no payment method; quota exhaustion 429s |
| Netlify | Static | Yes, 100 GB/mo | Yes, free plan suspends |
| Cloud Run | Container | Generous always-free tier | **No** — budget alerts only, no spending cap |
| Railway | Container | ~$5/mo | Yes — a configurable usage limit that stops services |
| Render | Container | Yes | Yes, but ~50 s cold start after 15 min idle |
| Fly.io | Container | No free tier | No |
| Azure Container Apps | Container | Free grant | Only while on credit ("spending limit") |
| AWS App Runner | Container | No | No, and no scale-to-zero |

GitHub Pages is excluded on capability, not cost: it cannot send response
headers, so `frame-ancestors` and the rest of the policy simply do not exist
there.

Cloud Run remains the right answer *if the container is what is being
deployed* — generous free tier, scale to zero, managed TLS. It is not chosen
here because GCP has no hard spending cap. The mitigations (budget alerts, a
Pub/Sub-triggered function that disables billing) are reactive and lag behind
usage, and that is a poor trade for a site whose entire server-side job is
handing over 870 KB of static bytes. If the container is ever deployed, Cloud
Run behind Cloudflare — so the CDN absorbs a spike before it reaches billable
origin requests — is the configuration to use.

### Cost shape

On a static host, zero. Nothing is billed and nothing can be.

The arithmetic mattered when the plan was a metered runtime, and it is worth
keeping for that case: egress is the only line that grows with traffic, at
**0.87 GB per 1,000 cold visitors** — less for anyone whose cache revalidates
to a 304 — so ten thousand visitors a month is under nine gigabytes. Single
dollars, if anyone were charging.

### Service settings

These apply to the container path; they are what a `gcloud run deploy` would
pass.

- **Concurrency high** (80+). A file server with no per-request state — one
  instance absorbs everything this site will see.
- **min-instances 0** to start. A static Go binary boots in milliseconds, so
  cold start is platform overhead, around a second. Revisit only if that
  first-visit delay bothers you.
- **max-instances low** (2–3). The only thing standing between a traffic spike
  and a surprise bill.
- **Memory 128–256 MiB.** All the Argon2 memory is spent in the visitor's
  browser, not here.

## The pipeline

One workflow on push to `main`: test, build, deploy. It exists —
[`.github/workflows/ci.yml`](.github/workflows/ci.yml) — and the gates are the
part already carrying weight.

- `go build`, `go vet`, `go test -race ./...` and a `go mod tidy` diff check.
  The suite includes the spec-decoder conformance vectors that keep
  [SPEC.md](SPEC.md) honest, the Dockerfile/allowlist drift test, and the
  `_headers`/served-response drift test.
- `golangci-lint` at a version pinned to the toolchain (see *Details that will
  bite*, below).
- `make dist`, then `wrangler pages deploy` to Cloudflare Pages — the same
  command a developer runs, so CI cannot assemble a site nobody can reproduce
  locally, and behind the same gates as the image publish for the same reason.

The image build and GHCR push stay in the workflow even though nothing deploys
from them: they prove the container still builds from a clean checkout and keep
the `Dockerfile`'s digest pins honest, and the pushed digest is a rollback
target if the static host ever turns out to be the wrong call. Pushing to
Artifact Registry only matters if the container is actually deployed.

If it is, authenticate with **Workload Identity Federation**, not a
service-account JSON key in a repository secret. GitHub's OIDC token is
exchanged for short-lived GCP credentials, so there is no long-lived secret to
leak and nothing to rotate. On a public security tool, a committed key pattern
would undercut everything else the project argues for.

### The two repository secrets

The deploy job reads `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN`.
Neither can be committed, so a fresh clone of this repository cannot deploy
until somebody sets them by hand, once.

**The account ID** is not a secret in any meaningful sense — it identifies, it
does not authenticate — and it is stored as one only so both values live in the
same place. `npx wrangler whoami` prints it; so does the dashboard URL, which
reads `dash.cloudflare.com/<account-id>/…` once you are logged in.

**The API token** is a real credential. At
`dash.cloudflare.com/profile/api-tokens`: *Create Token*, then scroll past the
templates to **Create Custom Token**. It needs exactly one permission row —

```
Account   ·   Cloudflare Pages   ·   Edit
```

— and, under *Account Resources*, an `Include` naming the account that holds
the project. Nothing else.

Three traps on that form, each of which cost a CI run here:

- **The first dropdown must read `Account`.** It defaults to `User`, and
  `Cloudflare Pages` does not appear in the second list until it says
  `Account`. A token without the permission still *authenticates* — wrangler
  resolves the account and prints it — and then fails on the API call with
  `Authentication error [code: 10000]` against
  `/accounts/<id>/pages/projects/<project>`. That reads like a bad token and is
  not one, which is what makes it expensive.
- **The scope selector exists only on the Custom Token form.** Start from a
  template and the permissions come pre-filled and locked, with no dropdown to
  find. Check also that you are under *My Profile → API Tokens* rather than
  *Manage Account → Account API Tokens*; the two pages look alike and offer
  different permission lists.
- **Not the Global API Key, and not the "Edit Cloudflare Workers" template.**
  The first authenticates everything in the account and cannot be revoked on
  its own; the second bundles Workers, KV, R2 and D1 for a job that deploys a
  directory of static files.

The token is shown once, on the final screen. Set both from there:

```fish
gh secret set CLOUDFLARE_ACCOUNT_ID
gh secret set CLOUDFLARE_API_TOKEN
```

Each prompts for its value and reads it off the terminal, so neither lands in
shell history. `gh secret list` then confirms both exist — it prints names and
timestamps, never values, because repository secrets are write-only once set.
Rotating a token is the same command again, and the workflow masks both in job
logs.

Verify the token before spending a CI run on it, since this is the exact call
the deploy makes:

```fish
set CF_ACCOUNT (npx wrangler whoami | grep -oE '[0-9a-f]{32}' | head -1)
read -s -P "Token: " CF_TOKEN
curl -s -H "Authorization: Bearer $CF_TOKEN" \
  "https://api.cloudflare.com/client/v4/accounts/$CF_ACCOUNT/pages/projects" \
  | head -c 400
```

`read -s` keeps the token off the screen, and quoting the URL matters in fish,
where a bare `<` would be read as a redirection.

`"success": true` and a list of projects means the token is correct. A second
`code: 10000` means the permission did not take, and editing the existing token
(⋯ → *Edit*) applies it without reissuing, so the secret already set stays
valid.

That output is worth reading for a second reason: it prints the project's
**name**, which is not necessarily the first label of its hostname. Cloudflare
appended a suffix to this project's domain because `hidden.pages.dev` was
taken, so `PROJECT: hidden` in the workflow serves
`hidden-7g0.pages.dev` — and a `--project-name` taken from the URL fails with
`The Pages project "…" does not exist`, after authenticating perfectly.
`wrangler pages project list` prints the two columns side by side.

## Explicitly deferred — not now

- **Embedding the assets into the binary.** A `//go:embed` behind a build tag
  would make the image a single file on `scratch`. Left out deliberately: the
  embed target cannot compile in a fresh clone, because `web/hddn.wasm` is
  gitignored, so a plain `go build ./...` would break for anyone cloning the
  repo. A build tag keeps that working — but it is a refinement, not a starting
  point.
- **An image for the CLI.** `cmd/hddn` reads a passphrase from an interactive
  terminal, so a container adds friction rather than removing it: a user would
  need `-it` and a volume mount just to reach their own files. Ship the CLI as
  tagged binaries instead and let the image be the website alone.
- **Fingerprinted asset filenames.** Would allow immutable caching, but
  `hddn.worker.js` hardcodes `./hddn.wasm` and the loader path is fixed.
  ETag revalidation gets most of the benefit for none of the rewriting.

## Details that will bite

- **`application/wasm` works in distroless.** `.wasm` is in Go's *builtin* MIME
  table (`mime/type.go`), not merely in `/etc/mime.types`, so it resolves
  correctly in an image that has no such file. Nothing to configure.
  `.webmanifest` is **not** in that table and resolves to empty — when the PWA
  work in [UI.md](UI.md) lands, register it explicitly.
- **Pin one Go version everywhere.** `go.mod` declares `go 1.26.5`. A
  `golangci-lint` built with an *older* Go than the code panics rather than
  reporting (`file requires newer Go version go1.27 (application built with
  go1.26)`) — which is why `ci.yml` pins **v2.13.2**, built with go1.27, and
  takes the Go version itself from `go.mod`. Pin the pair rather than
  rediscover the failure.
  `make wasm` copies `wasm_exec.js` from `$(go env GOROOT)/lib/wasm/`, so the
  loader and the module must come from the same toolchain — which the
  Dockerfile guarantees by doing both in one stage. Pin the builder image by
  digest and use the same version in CI so all three agree.
- **No CORS configuration needed.** `hddn.worker.js` uses
  `importScripts("./wasm_exec.js")` and `fetch("./hddn.wasm")` — both
  same-origin relative. `worker-src 'self'` and `connect-src 'self'` cover it.
- **HSTS behind a TLS-terminating proxy.** Cloud Run terminates TLS and
  forwards plain HTTP with `X-Forwarded-Proto`. The server never sees HTTPS, so
  gate HSTS behind an explicit flag set in the deploy rather than inferring it,
  and leave it off locally or you will pin your own browser to HTTPS for
  `localhost`.

## To-do

Ordered. Each step is independently verifiable, and steps 1–3 need no cloud
account and cost nothing.

### 1 — The server

Landed in `cmd/hddn-web` (#38), standard library only.

- [x] `cmd/hddn-web`: port resolution (`-port` › `$PORT` › `8080`), bound to
      `0.0.0.0`, with the resolved source logged and an out-of-range value
      rejected at startup. *(A flag value of zero means unset rather than
      "ephemeral port", which would leave the container reachable on an address
      nobody can predict.)*
- [x] Serve a fixed allowlist from `-dir` (8 files at the time; 10 since the
      Spec and About tabs added `spec.html` and `about.html`); 404 everything else, no directory
      listing. *(Assets are read into memory at startup, so a request either
      names an allowlisted asset or gets a 404 — there is no filesystem lookup
      for a request-supplied path, and so no traversal surface.)*
- [x] The full header set from *Response headers*, with HSTS behind a flag.
      *(Applied to every response, including 404s and 405s.)*
- [x] `Accept-Encoding` negotiation over the precompressed `.br` / `.gz`
      siblings, with `Vary: Accept-Encoding` and the `Content-Type` taken from
      the original extension. *(The siblings are optional: a working tree has
      none, since only the image build writes them.)*
- [x] Strong `ETag` per asset, computed once at startup, plus
      `Cache-Control: no-cache`. *(One hash per resource, suffixed per encoding
      — different encodings are different representations and must not share a
      tag.)*
- [x] `/healthz` → 200.
- [x] Explicit `ReadHeaderTimeout` and read/write timeouts; graceful shutdown
      on `SIGTERM`.
- [x] `httptest` coverage for the parts that are easy to get subtly wrong: flag
      beats env beats default; a `.br` response still carries
      `application/wasm`; a client sending no `Accept-Encoding` gets the raw
      file; a path outside the allowlist 404s. *(Mutation-checked: dropping
      `'wasm-unsafe-eval'`, treating `q=0` as acceptance, taking the content
      type from the `.br` sibling, omitting `Vary`, sharing one entity tag
      across encodings, replacing the allowlist with a directory read, and
      sending HSTS unconditionally each fail at least one test.)*
- [~] `make serve` target, then hide and reveal a real secret through it.
      *(Target added — `make serve PORT=9000` to override. **The browser
      round-trip is still pending**, and it is the check that matters: a CSP
      that got `'wasm-unsafe-eval'` or `worker-src` wrong fails in a browser
      console and nowhere else.)*

**Not covered by the tests: the listener itself.** They drive `ServeHTTP`
through `httptest.NewRecorder`, which exercises the whole handler — content
negotiation, conditional requests, `ServeContent` — but not the TCP wiring.
Step 3 closes that gap against a real socket.

### 2 — The image

Done. Built and run with podman 6.1.1, rootless.

- [x] Install `podman` — rootless by default, no daemon, and `podman build` /
      `podman run` are drop-in for the Docker commands.
- [x] `Dockerfile` per the section above, with both base images pinned by
      digest after the first pull.
- [x] `.dockerignore` — `.git`, `bin/`, `web/hddn.wasm`, `web/wasm_exec.js`,
      `web/smoke.html`, plus `.claude`, `spike/wasm/app.wasm` and `*.test`.
- [x] `make image`, `make image-run` and `make image-run-flag` targets. *(The
      last exists so the `-port` path is as mechanical to check as the `PORT`
      one; `CONTAINER=docker` overrides the tool.)*
- [x] Build it. **15.2 MB** against a ~15 MB estimate; the breakdown is under
      *Runtime posture*.
- [x] Run it on a **non-default** port two ways. `make image-run PORT=9000`
      logs `port_source: PORT environment variable`;
      `make image-run-flag PORT=9000` maps 9000→9090 and logs
      `port_source: -port flag`, so the flag beats the `PORT` baked into the
      image. Both serve the site, read-only and with all capabilities dropped.
- [x] Confirm the image has no shell, and that `web/README.md` and
      `web/smoke.html` did not travel. *(`podman export | tar -t` over the
      whole filesystem: no `sh`, `bash`, `dash`, `busybox`, perl or python
      anywhere, and `/web` held exactly 24 files — the 8 assets of the time with
      their `.br` and `.gz` siblings; 30 today, with the two document tabs. Neither excluded file is in the image, and the
      server 404s both paths.)*

A unit test guards the one piece of this that can rot silently: the
Dockerfile's `ASSETS` list and `assetNames` in `cmd/hddn-web/site.go` must
name the same files, or the image ships a set the server refuses to start on.

### 3 — Verify the headers before anything is public

Done. The whole justification for this architecture, proved locally rather than
discovered after launch.

Run against the container on port 9000, so the port paths and the headers were
proved in one pass.

- [x] `curl -sI localhost:9000/` — all six headers from the table present, and
      `Strict-Transport-Security` correctly absent with the flag off. They are
      on the 404 and the 405 too; the 405 also carries `Allow: GET, HEAD`.
- [x] `curl -sH 'Accept-Encoding: br' -o /dev/null -w '%{size_download} %{content_type}\n' localhost:9000/hddn.wasm`
      → `812775 application/wasm`. Gzip gives 1077300, no `Accept-Encoding`
      gives the raw 3839333, and every one of them keeps `application/wasm`
      and `Vary: Accept-Encoding`. The brotli representation carries its own
      `-br`-suffixed `ETag`; a conditional request with an asset's tag 304s.
- [x] `curl -sI localhost:9000/README.md` → 404. So does `/smoke.html`.
      `/healthz` → 200.
- [x] Load it in a browser with the console open. A CSP that forgot
      `'wasm-unsafe-eval'` or `worker-src` fails here and nowhere else — the
      Go tests assert the policy *string*, and only a browser can judge whether
      it is sufficient. Checked by hand against the container.

### 4 — The static build

- [x] `make dist` — `cmd/hddn-web -dist` writes the allowlisted assets and a
      generated `_headers` file, with tests asserting that the file matches
      what the server actually sends and that nothing outside the allowlist is
      published.
- [x] Prove the host parsed `_headers`. Planned as `wrangler pages dev`
      locally; overtaken by the real deployment, which answers the same
      question more strongly — the emulator can only show that *an*
      implementation parsed the file, and step 6 shows the production edge
      did.

### 5 — Registry and CI

Everything that needs no cloud account is done, in
[`.github/workflows/ci.yml`](.github/workflows/ci.yml) and
[`.github/dependabot.yml`](.github/dependabot.yml). One workflow rather than
several, because a job cannot `needs:` one in another workflow and the publish
step has to depend on the gates.

- [x] Test-and-lint workflow first. `go build`, `go vet`, `go test -race` and a
      `go mod tidy` diff check; `golangci-lint` pinned to **v2.13.2**, which is
      built with go1.27 — the linter reads the export data of what it analyses,
      so a binary built with an *older* Go than the code panics instead of
      reporting (the failure recorded under *Details that will bite*). The Go
      version comes from `go.mod` in every job, so CI and the Dockerfile's
      pinned builder cannot silently disagree. *(Turning the gate on took one
      fix: an unchecked `fmt.Fprintln` in the `-h` usage text.)*
- [x] Build and push to GHCR on push to `main`, tagged with the commit SHA and
      never `latest`, gated behind both jobs. It authenticates with the
      workflow's own `GITHUB_TOKEN` — no PAT, nothing in repository secrets —
      and writes the pushed digest to the run summary. Now that the deploy is
      static, that digest is a published artifact and a rollback target rather
      than the thing step 6 ships.
- [x] `make dist` in CI, published to Cloudflare Pages. In the same workflow
      and behind the same gates, for the reason the image publish already is:
      a deploy that can outrun its tests is exactly the failure the gate exists
      to prevent. Two guards, both needed — the job's `if:` keeps a pull
      request from reaching it, and `--branch main` is what makes the result a
      production deployment rather than a preview. It builds here rather than
      through Cloudflare's Git integration, whose build image pins its own Go
      version: `make wasm` copies `wasm_exec.js` out of `$GOROOT`, so a
      toolchain other than the one in `go.mod` desynchronises the loader from
      the module. Needs `CLOUDFLARE_API_TOKEN` (scoped to **Cloudflare Pages:
      Edit**, nothing else) and `CLOUDFLARE_ACCOUNT_ID` as repository secrets;
      *The two repository secrets*, above, is how to create and set them.
- [ ] GCP project, Artifact Registry repository, Workload Identity Federation
      binding — **only if the container becomes the deploy artifact after
      all**. Cloud Run pulls from Artifact Registry and not from GHCR, so this
      is the work that path still needs and the static deploy does not.
- [x] Automate the base-image digest bumps. The pins in the
      [`Dockerfile`](Dockerfile) are deliberately frozen, which also means a
      CVE fix in `golang:1.26-bookworm` or in the distroless base reaches the
      image only when somebody re-pins it — and nothing announces that.
      Dependabot's `docker` ecosystem watches both `FROM` lines and opens a PR
      when a pin falls behind its tag, so the update arrives as a reviewable
      diff and a green build rather than as a silent change under a moving tag.
      The `github-actions` ecosystem is there for the same reason — the actions
      in `ci.yml` are pinned to commit SHAs, which are pins into somebody
      else's repository — and `gomod` because one of the three direct
      dependencies is `golang.org/x/crypto`. The manual path stays valid:
      `podman pull` the tag, then
      `podman image inspect <image> --format '{{index .RepoDigests 0}}'`.

### 6 — Deploy

Live at **https://hddn.dev/**. Every check below was run against
https://hidden-7g0.pages.dev/ on 2026-09-20, after the deploy job went green;
that host, and `www.hddn.dev`, now answer with a 301 to `hddn.dev`.

- [x] Create the Cloudflare Pages project and deploy `dist/`. The project is
      named `hidden`; the `-7g0` in the hostname is a suffix Cloudflare added
      because `hidden.pages.dev` was taken, and mistaking one for the other is
      what the *two repository secrets* section above now warns about.
- [x] Custom domain and TLS certificate. `hddn.dev` is attached to the
      `hidden` project, with its DNS on Cloudflare. `.dev` is on the HSTS
      preload list, so it serves HTTPS-only from the first request. A Bulk
      Redirect rule (account level, so it is not in this repository) sends
      `hidden-7g0.pages.dev` and `www.hddn.dev` to it with a 301, keeping path
      and query string; *Include subdomains* is off, so preview deployments at
      `<hash>.hidden-7g0.pages.dev` are not redirected. `index.html` declares
      `https://hddn.dev/` as canonical, so search engines index one host.
- [x] Re-run the step 3 header checks against the live URL. All six headers
      arrive intact on `/`, and on a 404 as well — so the `_headers` file
      parsed and the CDN in front neither stripped nor rewrote anything.
      `Strict-Transport-Security` is present here and correctly absent
      locally: the flag is off in development and the host terminates TLS in
      production, which is the split *Details that will bite* predicted.
- [x] Confirm the host compresses `hddn.wasm`. It does, with brotli — but at
      its own quality, not q11:

      | | Bytes | vs. brotli-11 |
      |---|---:|---:|
      | Cloudflare, `Accept-Encoding: br` | 1,067,280 | +254,505 |
      | Cloudflare, `gzip` | 1,100,916 | |
      | Cloudflare, no negotiation | 3,930,931 | |
      | The image, brotli q11 | 812,775 | — |

      So the cold-visit cost is ~254 KB above what the container serves, on an
      asset that revalidates thereafter. That is the weakness this path was
      known to have, at roughly the size it was predicted to be (~200 KB), and
      it is not the 4 MB raw that would have made the container the better
      answer. The static deploy stands.

      One difference from the table under *Precompressed assets* — the
      uncompressed module measured 3,930,931 bytes here against 3,839,333
      there — was a real defect, and is **fixed**: `make dist` built without
      the `-trimpath -ldflags="-s -w"` the Dockerfile passes, so the static
      path shipped debug data the image did not. Both now build with
      `RELEASE_FLAGS` from the [`Makefile`](Makefile); the numbers above are
      from the deployment that preceded the fix, and the next deploy serves a
      module ~81 KB smaller.

      `Vary: Accept-Encoding` is **not** sent. The server sets it and the
      edge drops it, compressing per request and keying its own cache by
      encoding instead. Correct for this CDN, and a trap for anyone putting a
      second cache in front of it.
- [x] Confirm a missing path actually 404s. `/README.md`, `/_headers`,
      `/smoke.html` and a typo all return 404 with a 521-byte body — the
      `404.html` from #49, not `index.html`'s 9,130 bytes. `/healthz` 404s
      too: it was a server endpoint and the static deploy has no server, which
      is expected rather than a regression. `/index.html` 308-redirects to
      `/`, the host normalising its own canonical path.
- [x] Round-trip a CLI-produced PNG through the deployed artifacts. `hddn
      hide` wrote a stego PNG locally; `hddn.wasm` and `wasm_exec.js`
      downloaded from the live site revealed it under Node, recovering the
      plaintext byte-for-byte (including a non-ASCII character), and rejecting
      a one-character-short passphrase as `WRONG_SEED`. Argon2id derivation
      took 1,221 ms — the ~7× WASM penalty from
      [spike/wasm/README.md](spike/wasm/README.md), on desktop.

      **The browser UI itself is still unexercised.** This proves the deployed
      module and loader, not the deployed *page*: no worker boot, no CSP
      evaluation, no file-picker path. Loading the site by hand is still the
      only way to judge those, and it remains the first item of step 7.

### 7 — Before sharing the link

Not blocked by the container, but blocked by nothing else either.

- [ ] Mobile testing against the deployed site on a real mid or low-end phone —
      the open item in [UI.md](UI.md), and the browser default is a 128 MiB
      Argon2 allocation.
- [x] An "unaudited" caveat in the app footer, in all three locales
      (`web/i18n.js`). The disclaimer in [README.md](README.md) is not
      somewhere visitors look. *(Shipped together with a "no warranty, use at
      your own risk" notice in the footer and above the Hide button.)*
- [ ] `SECURITY.md` with a disclosure address.
- [ ] Favicon, meta description and social preview image.
- [ ] Publish the WASM module's build hash. It matters more now, not less: it
      is what lets a visitor verify the container served them the module the
      source actually builds.
