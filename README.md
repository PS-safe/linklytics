# Linklytics

Short-link + click-analytics app — a portfolio piece and personal daily-use tool.
Go auth/redirect/API service (repo root) + a Next.js dashboard (`web/`, milestone 2b).

See `PLAN.md` for the full v1 plan.

## Status

- **Milestone 1 — skeleton:** ✅ a link redirects on a public URL; each click is
  recorded off the hot path.
- **Milestone 2a — auth + owner-scoped links:** ✅ email/password signup-login-logout
  with opaque session cookies; every link belongs to a user.
- In-memory stores for now — the Neon-backed Postgres stores arrive at the deploy step.

## Run locally

```sh
go run ./cmd/server
```

```sh
# sign up — stores the session cookie in cookies.txt
curl -sc cookies.txt -X POST localhost:8080/auth/signup \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"password123"}'

# create a link — sends the cookie
curl -sb cookies.txt -X POST localhost:8080/links \
  -H 'Content-Type: application/json' \
  -d '{"target":"https://example.com"}'

# list your links
curl -sb cookies.txt localhost:8080/links

# follow the redirect (public, no auth) — use the returned slug
curl -I localhost:8080/r/<slug>
```

## Test

```sh
go test -race ./...
```

## Endpoints

```
POST /auth/signup     create account + session cookie
POST /auth/login      authenticate + session cookie
POST /auth/logout     revoke session
GET  /auth/me         current user            (session)
POST /links           create a short link     (session)
GET  /links           list your links         (session)
GET  /r/{slug}        public redirect + click
GET  /healthz         liveness
```

## Layout

```
cmd/server      service entrypoint (config, graceful shutdown)
internal/id     prefixed unique IDs
internal/link   domain: Link, Click, Store + in-memory backend
internal/api    HTTP handlers (auth, links, redirect)
web/            Next.js dashboard (milestone 2b)
```
