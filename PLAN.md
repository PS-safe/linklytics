# Linklytics — v1 Plan (LOCKED)

> Codename. A short-link + click-analytics SaaS. Rename before launch.
> Planning locked **2026-05-21**. §11 questions resolved 2026-05-21 — milestone 1 is unblocked.
> This is research mode's first real **product** — the goal is to *ship and operate it solo*,
> not to add another library to the shelf.

---

## 1. Why this product

It is the one product where a lib I already built (`shortlink`) is the core engine, the
operating cost is low (redirects are cheap), and shipping it closes the gap I actually have:
**I have built a shelf of parts and operated someone else's service, but never shipped and
operated my own.** Linklytics turns the shelf into a running business with users.

## 2. v1 definition — the smallest a stranger would pay for

Sign up → create branded short links on **one shared domain** → see **real click analytics**
(over time, by referrer, by device, by country) → manage links in a dashboard → **one paid
tier** that lifts limits. Nothing else.

A v1 is "done" when a stranger can: sign up → verify email → create a link → have someone
click it → see that click broken down in a chart → hit the free limit → pay → keep going.
All on production domains. (Full gates in §12.)

## 3. Architecture — LOCKED

**Decision: two services, one Postgres. Run the Go binary in production.**

```
  short domain  sho.rt/abc ─────────────►  Go redirect+API service (Render free; warm host @ launch)
                                              • redirect hot path (302 + write click_event)
                                              • link CRUD + analytics API
  app.<domain>  ──────────►  Next.js (Vercel)  • Stripe webhook receiver
   dashboard UI  ◄── React/TS ──┘   │            • owns the canonical Go libs as deps
                                    └──► calls Go API (CORS, cookie on .<domain>)

                    both services ─────►  Neon Postgres (single DB)
```

- **Redirect + control API + billing webhooks: Go on Render free tier (build phase).** Deploys
  the binary from the repo, **no card required** — the only payment method available is a prepaid
  card that cloud fraud screening rejects (Fly bounced it; see memory). Caveat: Render free
  cold-starts after ~15 min idle, slowing the *first* redirect after a quiet spell. Acceptable
  while building (milestones 1–4); the redirect hot path moves to a **warm host (Vultr — takes
  PayPal/crypto) at launch (milestone 5)**, funded once there's revenue. It is still a long-lived
  Go process running the canonical libs for real — the operate-the-goal point holds.
- **Dashboard: Next.js (App Router) on Vercel.** Serves the React/TS *learning* goal in the
  same project. The browser talks to the Go API directly; session cookie is scoped to the
  parent domain (`.<domain>`) so `app.` ↔ `api.` is same-site cross-origin — real Layer 8
  (cookies/CORS/credentials) practice.
- **One Neon Postgres** for both services. Already proven in `/lab`.

**Rejected alternative — lift the `/lab` TS-on-Vercel stack.** Ships ~1 week faster and reuses
the template verbatim, but: (a) it only re-exercises the demo-port muscle I already have, (b)
Vercel can't run webhookd's `SKIP LOCKED` worker, capping the upsell, (c) it skips the exact
deploy/operate work that is the entire point. Rejected on goal-fit, not on speed.

## 4. Tech stack — LOCKED

| Concern | Choice | Note |
|---|---|---|
| Backend lang | Go 1.23+ | canonical libs are Go; goal is to operate a Go service |
| HTTP | std `net/http` ServeMux (1.22 routing) | libs expose `net/http` middleware; no framework needed |
| DB access | `pgx` pool + `sqlc` | sqlc for product queries (analytics rollups); shared pool with libs |
| DB | Neon Postgres | serverless, branching, free tier; same as `/lab` |
| Redirect/API host | Render free (build) → Vultr warm (launch) | no card needed to start; prepaid blocks paid hosts until revenue |
| Frontend | Next.js App Router on Vercel | React/TS learning goal |
| Email | `mailer` → Brevo | free path that allows arbitrary recipients (see prior research) |
| Payments | Stripe Checkout + Customer Portal + webhook | not in any lib; payouts need a Thai bank acct (milestone 5) |
| UA/geo enrich | UA-parse pkg + embedded MaxMind GeoLite2-Country (free) | edge-header path died with Fly; embed the DB in the binary (§9) |

## 5. Data model — DDL sketch (Neon)

```sql
-- tenant boundary
workspaces(id pk, name, owner_user_id fk, plan default 'free',
           stripe_customer_id, created_at)

-- auth lib owns hash + session shape; product owns profile + membership
users(id pk, email unique, password_hash, email_verified_at, created_at)
sessions(token_hash pk, user_id fk, expires_at, created_at)        -- auth lib shape
memberships(workspace_id fk, user_id fk, role)                     -- RBAC; v1 = single owner

-- the links
links(id pk, workspace_id fk, slug unique, target, created_by fk,
      created_at, archived_at)                                     -- one global slug namespace in v1

-- the analytics core (net-new; this is the product)
click_events(id pk, link_id fk, ts default now(),
             referrer, ua_device, ua_browser, country, ip_hash)    -- ip hashed, never stored raw

-- public API
api_keys(id pk, workspace_id fk, key_hash, prefix, name,
         last_used_at, created_at, revoked_at)

-- billing
subscriptions(workspace_id fk, stripe_subscription_id, status,
              plan, current_period_end)
processed_events(stripe_event_id pk, processed_at)                 -- Stripe webhook idempotency
```

Indexes: `links(workspace_id)`, unique `links(slug)`, `click_events(link_id, ts)`,
`click_events(ts)`. **Rollups:** query `click_events` live with `date_trunc` at v1 volume; add a
daily-rollup table only when it hurts (recorded as a known scaling step, not v1 work).

## 6. Reuse map — what the shelf actually contributes (honest)

| Lib | v1? | Contributes | Honest caveat |
|---|---|---|---|
| **auth** | ✅ v1 | argon2id, opaque sessions, RBAC middleware, `Store` iface against Neon | clean drop-in |
| **mailer** | ✅ v1 | verify, password-reset, weekly-report emails (Brevo) | already built to unblock auth |
| **ratelimit** | ✅ v1 | `net/http` middleware; memory backend (single instance) | swap to Redis/Upstash only when >1 instance |
| **shortlink** | ◑ v1 | **`slug` pkg only** (generation + collision retry) | its `Store.Resolve()` does `count++`, **insufficient for analytics** — redirect+events owned by the product |
| **queryhelper** | ⏳ v1.5 | links + click-log filter/sort/paginate | only slice+gorm backends; product is pgx/sqlc → **needs a pgx/sql backend** (lib improvement) or hand-write list SQL for v1 |
| **webhookd** | ⏳ v1.5 | `link.clicked` → customer endpoint (upsell) | needs the worker host; not a v1 feature |
| fileservice | ✕ | — | not used |

**Net: 3 clean drop-ins (auth, mailer, ratelimit) + shortlink's slug pkg.** queryhelper and
webhookd are v1.5 — and queryhelper's pgx backend is itself a worthwhile lib upgrade. This is
less than the "6/7 parts" headline; the headline assumed the libs fit the product's data layer,
and the redirect/analytics rewrite + the pgx/gorm split say otherwise.

## 7. Net-new gap list — what no lib gives you (ordered, effort)

| # | Net-new | Effort | Why it's the real work |
|---|---|---|---|
| 1 | Click-event analytics: `click_events`, redirect-path insert, UA→device, IP→country, rollup queries + charts | **L** | the differentiator; the redirect hot path is rewritten, not reused |
| 2 | Dashboard UI: links CRUD, analytics charts, settings, billing screens | **L** | the bulk of net-new frontend (and the React learning) |
| 3 | Stripe billing: Checkout, Customer Portal, **receiving** Stripe webhooks, plan-gating | **L** | not in any lib; receiving Stripe ≠ webhookd (which sends) |
| 4 | Multi-tenant data model: workspace/owner on every row | **M** | shortlink has no tenancy |
| 5 | API keys: issue / hash / scope for the public create-link API | **M** | auth gives the hashing pattern; issuance UX is new |
| 6 | Deploy + operate: Render→Vultr, Neon, TLS, structured logs, metrics, uptime check, backups | **M** | ← *this is the goal, not overhead* |
| 7 | Custom domains (per-tenant CNAME + on-demand TLS) | **L** | the hard one — **v2**, not v1 |

## 8. Build milestones — each leaves something runnable

1. **Skeleton in prod on day one.** Monorepo scaffold, Go service + Neon, redirect path live on
   the Render URL, `/healthz`, structured logs, Render deploy. *Closes the operate gap before
   features pile up.*
2. **Auth + dashboard shell.** signup / verify / login (auth + mailer), empty dashboard behind
   the session cookie, CORS sorted.
3. **Links CRUD + analytics — the heart.** the `Resolve()`→event-insert rewrite, links list,
   the charts. Spend the time here.
4. **Limits + API keys.** ratelimit per tier, public create-link API with keys.
5. **Billing + launch.** Stripe one paid tier, plan-gating, warm host (Vultr), real domain.
   Now it's a business.
6. **v1.5:** webhookd `link.clicked`; queryhelper pgx backend. **v2:** custom domains.

## 9. The two hard problems + approach

**(1) Analytics on the redirect hot path.** The redirect must stay fast *and* record a rich
event. Approach: resolve slug→target from an in-process cache (warm), 302 immediately, then
write the `click_event` **after** the response (goroutine / fire-and-forget with a bounded
worker), never blocking the redirect. UA parsed from the request; country via an embedded
MaxMind GeoLite2-Country DB lookup (no edge header on Render); IP hashed, never stored.
Target p95 < 50ms warm (§12).

**(2) Receiving Stripe webhooks.** Must be signature-verified and **idempotent** (Stripe retries;
the same event can arrive twice). Approach: verify signature, dedupe on Stripe event id in the
`processed_events` table, then apply. Treat `checkout.session.completed` and
`customer.subscription.updated/deleted` as the source of truth for `subscriptions`, never trust
the client redirect.

## 10. v1 cut line — explicit non-goals

Custom domains · teams / seats / invites · webhookd click delivery · QR codes · link expiry ·
password-protected links · A/B link rotation · bulk import · mobile app · SSO. All real, all later.

## 11. Open questions — status (resolved 2026-05-21)

1. **Repo + module path** — ✅ RESOLVED. Monorepo `github.com/PS-safe/linklytics`: Go service at
   root, Next.js in `web/`.
2. **Host** — ✅ RESOLVED. **Render free tier** for build (no card; prepaid blocked — see memory),
   warm host (Vultr) at launch. Supersedes the Fly decision once in §3/§4.
3. **Geo source** — ✅ RESOLVED. Embed **MaxMind GeoLite2-Country** in the Go binary.
4. **Free-tier limits + price** — 🟡 PROVISIONAL. Free: 25 links / 1k clicks-mo / 30-day
   retention. Pro $9/mo: 500 links / 50k clicks-mo / 1-yr / API + webhooks. Confirm before
   milestone 5; does **not** block milestones 1–4.
5. **Brand + domains** — 🟡 OPEN (launch dependency, not a code blocker). Brand = **PS-Safe**.
   Short-link domain TBD (a brand domain is long for a shortener — known compromise). Ownership +
   TLD unconfirmed; registrar must accept the prepaid card or PayPal.

Milestone 1 (skeleton in prod on Render) is unblocked. The two 🟡 items gate milestone 5, not the start.

## 12. Definition of done — v1 quality gates

- [ ] End-to-end on prod domains: signup → verify → create link → external click → see it
      broken down in a chart → hit free limit → pay → continue.
- [ ] Redirect p95 < 50ms warm; click write never blocks the 302.
- [ ] Auth: session cookie `HttpOnly`+`Secure`+`SameSite`, argon2id, login rate-limited.
- [ ] Stripe webhook signature-verified **and** idempotent.
- [ ] Dashboard Lighthouse ≥ 90 performance & accessibility (the `/lab` bar).
- [ ] Operate: structured logs, a metric or two (redirects/sec, error rate), an external uptime
      check, and a confirmed Neon backup/restore. *Without this it's deployed, not operated.*
```
