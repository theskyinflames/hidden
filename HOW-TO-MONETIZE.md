# How to Monetize — Secret Hide/Reveal

A working record of the monetization discussion for the secret hide/reveal
product. It captures a pricing proposal, its strengths and weaknesses, and a
reframe that prices the thing users actually value.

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
