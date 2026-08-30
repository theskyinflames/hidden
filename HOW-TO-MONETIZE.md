# How to Monetize — Secret Hide/Reveal

A working record of the monetization discussion for the secret hide/reveal
product. It captures a pricing proposal, its strengths and weaknesses, a
reframe that prices the thing users actually value, and — in §6 — what changes
if custody of the secret stays with the customer.

> **Premise.** The product lets a user *hide* a secret now and *reveal* it later.
> Under the new **generic secret** approach, hide/reveal are high-frequency
> operations across several use cases (one-time shares, stored credentials,
> longer-lived "vault" items). That frequency is what reopens the question of
> charging for hide/reveal.
>
> All prices, sizes, and durations below are **illustrative placeholders** to
> show the shape of the model, not final numbers.

---

## 1. The proposal: pay for hide/reveal operations

The user pays for a number of hide/reveal operations:

- Hiding a secret is the paid act; **the reveal is included in the price.**
- A paid hide comes with a **time-bounded guarantee** of revealability. During
  the guaranteed window, reveal is guaranteed. After it expires, revelation is
  **allowed but not guaranteed** (best-effort).
- How many reveals a single hide entitles you to is left open for now.

---

## 2. Strengths

- **Charges at peak willingness-to-pay, and removes friction at the worst
  moment.** The user is most motivated when hiding something valuable. Bundling
  the reveal into that price means you never charge them at the anxious moment
  they need the secret back — the retrieval stays effortless and reliable.
- **Prepaid bundles are good revenue mechanics.** Operations-as-credits give
  upfront cash, deferred-revenue smoothing, and breakage (unused credits) as a
  margin tailwind. Easy to sell in packs.
- **The time-bounded guarantee is a clever cost lever.** Availability has an
  ongoing cost; an open-ended "revealable forever" promise is an unbounded
  liability. Capping the *guaranteed* window lets you tier storage,
  garbage-collect, or degrade SLA on the long tail without the harsh optics of
  outright deletion — "best-effort after expiry" keeps goodwill.
- **Natural renewal loop.** "Extend the guarantee" turns a one-time hide fee
  into recurring revenue on the items users actually care about, and it is
  self-selecting: only valuable secrets get renewed.
- **Simple mental model.** "Pay to hide; reveal is included" beats per-reveal
  metering on comprehensibility, which helps conversion.

---

## 3. Weaknesses / Risks

- **It prices the *operation*, but the value is the *guarantee* — and those
  diverge.** A reveal is cheap to serve; what people pay for is the assurance the
  secret will be there when needed. Anchoring price to "operations" risks
  under-capturing the real monetizable asset (guaranteed retention time).
- **Pricing is weakest exactly where user value is highest.** The most valuable
  secrets are set-and-forget: recovery keys, dead-man switches, break-glass
  credentials — needed *after* the guaranteed window, when you have downgraded to
  best-effort. The users who would pay the most face the biggest reliability
  cliff at the worst time.
- **"Allowed but not guaranteed" is a subtle trust cliff.** Most users will not
  internalize the difference. A single "I relied on it and it was gone (but
  technically within terms)" story is reputationally toxic for a *secrets*
  product, where trust is the whole business.
- **The deferred "how many reveals" question actually drives the economics —
  and probably is not one number.** One-time share wants exactly 1
  (self-destruct); a stored credential wants many-within-window; unlimited
  invites reveal-hammering if a reveal is expensive to serve. Likely needs
  per-use-case policies, which complicates the "simple bundle" story.
- **Metering "operations" invites gaming and edge cases.** Does a failed reveal
  count? Re-hiding the same secret? Editing? A 10-byte and a 10 MB secret cost
  very differently but may burn the same "operation," decoupling price from cost.
- **Charging to hide in a market full of free.** One-time-secret tools and
  password managers set a free anchor. The pitch has to be explicitly "you are
  buying the *guarantee / longevity*," or it reads as paywalling something users
  expect to be free.

### Central tension

The model prices **operations**, but the product's value is **guaranteed
availability**. The strongest version of the proposal reframes the unit of sale
accordingly — keeping every strength above while defusing the "high-value,
forgotten secret expires" landmine.

---

## 4. The reframe: sell Guaranteed Availability

Stop selling operations; sell a **Guarantee** — a promise that a hidden secret
stays revealable for a committed window. Reveal is bundled inside that promise;
**duration (and size) is what you price.**

### 4.1 The primitive

A **Guarantee** = `{ duration, size tier, reveal policy, assurance level }`,
attached to a secret at hide time.

- **duration** — how long revealability is guaranteed (the price driver)
- **size tier** — small string/keys vs. large files (the real cost driver)
- **reveal policy** — one-shot vs. many-within-window (resolves the deferred
  question; see §4.4)
- **assurance** — best-effort (no remedy) vs. SLA-backed (remedy if you fail)

Internally, meter everything in one honest unit: **GB-months of guaranteed
retention.** Users buy friendly tiers; COGS and margin stay legible underneath.

### 4.2 The lifecycle (the spine that makes "guaranteed vs. best-effort" trustworthy)

```
Day 0        hide → GUARANTEED window begins
  │
  │  ← SLA-backed: reveal guaranteed, remedy if we fail
  ▼
Window end   → GRACE (e.g. +30d): best-effort, loud "expiring" warnings, 1-click renew
  │
  ▼
Grace end    → COLD (up to a retention cap): reveal still allowed, slower, no SLA,
  │                                            optional small unlock fee
  ▼
Retention cap → crypto-shred / delete
```

Expiry is not a wall, it is a **ramp with warnings and a renew button.** The user
never silently loses a secret inside a window they paid for, and the downgrade is
gradual and pre-announced — this is the fix for the trust cliff in §3.

### 4.3 Concrete tier ladder (numbers illustrative)

| Tier | Reveal policy | Size cap | Guaranteed window | Assurance | Price |
|---|---|---|---|---|---|
| **Ephemeral** (free funnel) | 1 reveal, self-destruct | 5 MB | up to 7 days | best-effort, no remedy | $0 |
| **Share+** | 1 reveal | 100 MB | up to 30 days | SLA, refund of fee | ~$2 / secret |
| **Timed** | unlimited, fair-use | S / M / L | pick 30d · 90d · 1y | SLA, refund + credits | ~$5 (30d·S) → ~$60 (1y·L) |
| **Vault** (subscription) | unlimited, fair-use | quota (e.g. 25 GB) | **until cancelled** | SLA, refund + credits | ~$8/mo or $80/yr |
| **Enterprise / API** | policy per key | custom | contractual | custom SLA, BYOK/audit | GB-month volume |

Two shapes, one primitive: **Ephemeral / Share+** are the one-time-share product;
**Timed / Vault** are the long-lived product. Both are different packagings of
guaranteed GB-months.

### 4.4 How the reframe resolves the open questions

- **"How many reveals?"** It stops being the meter and becomes a **policy
  attribute of the tier**: exactly `1` for one-time lines;
  **unlimited-but-rate-limited** (e.g. N reveals/hour) for Timed / Vault.
  Rate-limiting protects against cost blowups and abuse without the
  user-hostile feel of a hard reveal count.
- **"What's the remedy when a guaranteed reveal fails?"** Bounded and
  affordable: **refund of that secret's guarantee fee + service credits,
  capped**, explicitly *excluding* consequential damages in ToS. That cap is
  what makes the word "guarantee" sellable without unlimited liability.
- **The set-and-forget landmine.** Addressed structurally by **Vault
  (subscription)**: the guarantee holds as long as the user pays, so the
  highest-value / longest-lived secrets live in the tier designed never to lapse
  silently.

### 4.5 Worked example

Alice hides a recovery key. She picks **Timed · Small · 1 year → ~$12.** For that
year, reveal is SLA-backed. At month 11 she gets renewal nudges; she extends
another year, or lets it slide into 30-day grace (best-effort, loudly warned) →
cold (revealable, slower) → deletion at the retention cap. If *our* fault makes
it unrevealable during the guaranteed year, she gets the $12 back + credits.
Clean, bounded, and priced on the thing she actually valued: a year of certainty.

---

## 5. Open knobs / decisions

Each materially shifts the model:

1. **Grace + cold + cap lengths** — set the true storage liability and the
   "best-effort" reputation surface.
2. **Size: bucketed tiers vs. metered GB** — buckets are simpler to sell;
   metering matches cost better if payload sizes vary wildly.
3. **One-time vs. subscription emphasis** — lead with per-secret Timed purchases
   (transactional) or push Vault (recurring, better LTV)?
4. **Remedy cap** — the dollar/credit ceiling that defines how much guarantee you
   can afford to sell.
5. **One product or two?** One-time self-destruct share and long-lived vault have
   opposite reveal-count and retention needs; forcing both into one bundle is
   where the model strains most.

### Possible next steps

- Model the unit economics of a GB-month at a target margin.
- Design the exact renewal / expiry notification flow that keeps the trust cliff
  from biting.
- Pressure-test one use case (one-time share vs. vault) end to end.

---

## 6. Custody: local-only vs. escrow

§4 assumes the service stores the secret — retention windows, SLAs and
crypto-shred all imply a server. The shipped product is the opposite: the CLI
touches only local files, and the browser app runs entirely in the tab. This
section works out what actually changes if custody stays with the customer, and
what can be sold in that world.

### 6.1 Custody is the only difference

The carrier PNG is a **self-describing ciphertext**: magic header, format
version, KDF id, the exact Argon2 parameters, salt, nonce and sealed payload all
travel inside the image. That is why a CLI-made image decodes in the browser
with no flags. No reveal depends on server-side state.

So on the security axis, "local-only" and "we store an opaque blob" are the same
product, and **custody of that PNG is the entire difference.** Two asymmetries
follow from custody, and only two:

| | Local-only (customer holds the PNG) | Escrow (we hold the PNG) |
|---|---|---|
| Confidentiality | identical — the key never leaves the client | identical |
| Metadata surface | none | who stored what, when, size, IP, reveal frequency |
| Legal surface | nothing to subpoena, nothing to breach | subpoena target, breach headline |
| Durability | the customer's problem | ours — and the thing being sold |

Local-only is strictly better on metadata and legal exposure. Escrow is better
on durability, and that is the *only* thing it adds. Everything in §4 is a way
of charging for that one addition.

### 6.2 What local-only sells instead: format permanence

Local custody does not remove the ability to sell a guarantee — it changes which
guarantee. The customer's long-tail fear is no longer "did someone keep my
bytes"; their Dropbox will outlive this project. It is:

> **"I will still have this PNG in 2036 — will anything still decode it?"**

That is ownable, and it is the mirror image of §4's promise: it survives the
vendor disappearing, which a storage SLA explicitly does not. The deliverables
are concrete:

- a **published, versioned format spec**, so the image is decodable without us;
- a **frozen, signed offline decoder** — a single static, reproducibly-built
  binary — that the customer archives next to the image;
- a **backwards-compatibility commitment**: every future version reads every
  past format version. (The header already stores the Argon2 parameters
  precisely so old images stay decodable when the defaults change.)

Revenue shape: a paid pro/desktop licence or a per-seat team licence, not a
subscription. Lower LTV than Vault and no renewal loop — but it is the honest
shape of a local-only product, and it needs no architectural change to what
already exists.

### 6.3 Publishing the spec

The permanence guarantee **is** the published spec — publication is the
mechanism, not the marketing wrapped around it. The obvious objection: a spec
that says how to *reveal* also says how to *hide*. Correct — they are one
document and it cannot be half-published. It costs less than it appears:

- **The design already assumes a public format.** Confidentiality rests entirely
  on the passphrase → Argon2id → HKDF → {encryption key, permutation key}. An
  attacker who knows the format perfectly still cannot locate the nonce and
  ciphertext, which are scattered by a ChaCha20-keystream-seeded shuffle keyed
  from the permutation key — and locating them would not help against
  XChaCha20-Poly1305. A format whose secrecy mattered would be a design bug,
  not an asset.
- **Nothing invented is being given away.** Argon2id, HKDF, XChaCha20-Poly1305
  and LSB matching are textbook, deliberately so. A competitor's cost is
  rebuilding the product, not learning the bit layout.
- **The format already ships to strangers.** The WASM binary reaches every
  browser user's tab and `WASM_API.md` freezes the JS contract. Recovering the
  layout from those is easier than from a private repository.

**The real cost is detectability, not disclosure.** The fixed header/salt slot
already means an observer can tell an image came from this tool. Publishing does
not create that weakness, but it does widen who can exploit it — from "someone
who obtains the binary and reverses it" to "anyone with a five-line script." The
ceiling of that attack stays *"this PNG came from `hidden`"*, never *"here is
the secret."*

**Decision: publish** — unless plausible deniability is worth more than
permanence. It cannot be both: a private spec means the customer's only decoder
comes from a company that may not exist, which is precisely the promise being
sold.

If deniability wins instead, that is a design change and not a documentation
policy: drop the fixed header, derive positions from the passphrase alone, and
have `reveal` trial-decrypt. The cost is the self-describing parameters that
currently let CLI and browser images interoperate, and that let the Argon2
defaults be retuned without orphaning existing images.

### 6.4 How this lands on open knob #5

Knob #5 ("one product or two?") is really a custody question, and the two
answers have different revenue physics:

| | Custody with the customer | Custody with us |
|---|---|---|
| What is sold | software + format permanence | storage duration (§4) |
| Guarantee | "decodable in 2036 without us" | "these bytes survive N months" |
| Metering | per licence / per seat | GB-months |
| Revenue | one-time or per-seat, low LTV | recurring, higher LTV |
| Trust story | structural — there is no server | promissory — we cannot read it |
| Survives vendor death | yes | no |

Both run on the same crypto core, so this is a packaging fork rather than a
rewrite. A staged reading: ship the local tier as the free / one-time trust demo
and funnel, and treat §4's escrow tiers as a later, separately-architected
product whose upgrade pitch stays honest — you are not buying secrecy, which you
already had, but durability, which local custody genuinely cannot give you (a
lost laptop is a lost secret).

One line needs writing once and then never softening: if escrow ships, "the
secret never leaves your device" becomes "your *key* never leaves your device."
Users read those as the same sentence right up until a journalist does not.

### 6.5 Where the guarantee lives

§6.3 decides *to* publish; this decides *where*. The distinction matters because
the promise is "decodable in 2036 **without us**" — anything served from our own
domain fails on exactly the day it is needed.

**Decided against:**

- **A third tab in the web app.** The nav is two verbs — *Hide a secret* /
  *Reveal a secret* — and a reference document is not a third action. If the
  spec is surfaced in the app at all it belongs behind a footer link to a static
  page, not as a peer of the two things the app does.
- **A spec pointer in the output PNG.** Carrying a URL in a `tEXt` chunk would
  make the image self-describing to a human, converting the detectability
  conceded in §6.3 ("a tool can spot the fixed header slot") into a legible
  label announcing that the file carries a secret. Too large a concession.

**Decided: a separate public repository, distinct from the implementation
repo.** This is the clean resolution of §6.3's tension — it publishes the
*format* without open-sourcing the *product*. The implementation repo stays
private; the spec repo carries everything a stranger needs to decode an image
after we are gone.

**Consequence to accept: the spec repo has to carry a reference decoder.**
§6.2's second deliverable is a signed offline decoder, and the word that makes
it credible is *reproducible*. A binary nobody can rebuild from source is a
promise, not a guarantee — and it is the same kind of promise the escrow model
makes, which is what local custody was supposed to avoid. Reproducibility needs
source. So the spec repo carries a **minimal, reveal-only reference decoder**:
no UI, no hide path, no product code, implementing nothing beyond the published
spec. It gives away no more than `SPEC.md` already does, and it is what turns
the guarantee from a document into something a non-cryptographer can actually
run.

**Contents of the spec repo:**

| Artifact | Purpose |
|---|---|
| `SPEC.md` | the normative format, versioned per format version, English only |
| Reference decoder | reveal-only, minimal deps, reproducible build, signed releases |
| Test vectors | a handful of (carrier PNG, passphrase, expected secret) triples that pin the format and let any re-implementation prove itself |
| Compatibility statement | the §6.2 commitment: every future version reads every past format version |

Test vectors are what make a spec genuinely re-implementable rather than
nominally public; for a crypto format they are the difference between a document
and a standard.

**Mirroring.** At least one copy outside our control, or the "without us" clause
is unbacked: an Internet Archive snapshot at minimum, and a Zenodo DOI per
format version if a citable frozen artifact is wanted.

**Interim state.** `SPEC.md` currently lives in this repository so the format
is written down and reviewable now; moving it — with the reference decoder and
test vectors — into the public spec repo is the step that actually delivers the
guarantee, and is still pending.

**Still open:** whether the reference decoder is a second Go implementation or
the extracted reveal path of the existing `internal/lib`; and whether the spec
repo is versioned in lockstep with the format version or carries all versions in
one document.

### 6.6 "If the spec is public, why would anyone pay?"

The obvious objection to §6.3–6.5, and the one that has to be answered before
`SPEC.md` is published: if anyone can build a coder/decoder from the document,
what is left to sell?

**The spec is not what makes a clone possible.** Every idea in it is public and
has been for years — LSB matching, Argon2id, HKDF, XChaCha20-Poly1305, keyed
pixel permutation. Anyone wanting to build a steganographic secrets tool can do
so today without ever reading our document; there is no invention in `SPEC.md`,
only recorded *choices*. What publication uniquely enables is an
**interoperable** clone — one that reads images this tool produced. That is a
much narrower thing than "copy the product," and it names the real cost
precisely: what publication trades away is **format lock-in.** A competitor can
say "reads and writes `hidden` images, free," and a user's existing images stop
being a reason to stay. That is the loss to accept knowingly — not the
algorithm, which was never ours to keep.

**The people who can act on it were never customers.** Implementing the spec
correctly — Argon2id parameters, padding validation, nonce handling, the
rejection-sampling permutation — is developer work. Someone able to do it can
equally write their own password manager, and does not buy one. That is not
lost revenue; it is revenue that never existed.

**Nobody has ever paid for an algorithm.** They pay for a maintained artifact
and someone standing behind it. Concretely, what a buyer gets that a
spec-follower does not:

| | Buyer | Spec-follower |
|---|---|---|
| Correctness | a reviewed, signed, reproducible build | their own hand-rolled crypto — the single most notorious category of code to get subtly wrong, and here the bug is silent until the day the secret will not come back |
| Coverage | browser and CLI, images interoperable both ways, JPEG carriers, downscaling, capacity limits, 0/255 boundary handling, three languages | whatever they finish |
| Continuity | new platforms, new OS versions, format compatibility maintained | their own maintenance burden, forever |
| Recourse | someone is responsible if it fails (§4.4) | a document has no warranty |

This is the ordinary situation of every product built on a public format — zip,
PDF, git, SQLite. Whether the format is published has never been what
determines if the software around it sells.

**And the inversion that matters most:** for the product in §6.2 the public spec
is not a reason to withhold payment, it is the reason the thing is worth paying
for. What is sold there is "this image still decodes in 2036, even if we are
gone." That promise is worth nothing if the format is secret, because a closed
format means the customer's only decoder comes from a company that may not
exist. The customer pays *because* the spec is public, not despite it.

#### 6.6.1 The honest caveat

Publishing costs little here — but partly because there was not much to lose.
The local-only branch has thin willingness-to-pay on its own merits: a one-time
purchase, no recurring loop, and a free anchor set by every open-source stego
tool. That was true before a line of `SPEC.md` existed.

So: **the monetization question is upstream of the spec question.** Publishing
neither harms it nor fixes it. §4's escrow tiers exist precisely because the
local-only branch does not carry much revenue by itself, and that tension —
not this one — is where the remaining work is.
