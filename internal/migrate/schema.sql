-- Linklytics schema. Idempotent (CREATE ... IF NOT EXISTS) — safe to run repeatedly.
-- Applied automatically on startup (internal/migrate); also runnable by hand in
-- the Neon SQL editor. Auth tables are derived from PS-safe/auth migrations 001–003.

-- ---- auth (users, sessions, + verification/reset for forward-compat) ----
CREATE TABLE IF NOT EXISTS users (
    id            TEXT        PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'user',
    verified_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_users_email_lower ON users (lower(email));

CREATE TABLE IF NOT EXISTS sessions (
    token_hash  TEXT        PRIMARY KEY,
    user_id     TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id    ON sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions (expires_at);

CREATE TABLE IF NOT EXISTS email_verifications (
    token_hash   TEXT        PRIMARY KEY,
    user_id      TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email        TEXT        NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    consumed_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_email_verifications_user_id ON email_verifications (user_id);

CREATE TABLE IF NOT EXISTS password_resets (
    token_hash   TEXT        PRIMARY KEY,
    user_id      TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at   TIMESTAMPTZ NOT NULL,
    consumed_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_password_resets_user_id ON password_resets (user_id);

-- ---- linklytics core (links + click events) ----
CREATE TABLE IF NOT EXISTS links (
    id          TEXT        PRIMARY KEY DEFAULT ('lnk_' || replace(gen_random_uuid()::text, '-', '')),
    owner_id    TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug        TEXT        NOT NULL UNIQUE,
    target      TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_links_owner_created ON links (owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS click_events (
    id        BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_id   TEXT        NOT NULL REFERENCES links(id) ON DELETE CASCADE,
    ts        TIMESTAMPTZ NOT NULL DEFAULT now(),
    referrer  TEXT
);
CREATE INDEX IF NOT EXISTS idx_click_events_link_ts ON click_events (link_id, ts);
