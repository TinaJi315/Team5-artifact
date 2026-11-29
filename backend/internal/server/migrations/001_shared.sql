-- PC Store database. Money is stored in cents (CAD).

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         text NOT NULL,
    display_name  text NOT NULL CHECK (length(display_name) BETWEEN 2 AND 40),
    password_hash text NOT NULL,
    role          text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'staff', 'admin')),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_users_email ON users (lower(email));
CREATE UNIQUE INDEX ux_users_display_name ON users (lower(display_name));

-- Only the SHA-256 of the cookie token is stored.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX ix_sessions_user ON sessions(user_id);

CREATE TABLE notifications (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL,
    payload    jsonb NOT NULL DEFAULT '{}',
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_notifications_user ON notifications(user_id, created_at DESC);

-- CPUs and GPUs that listings and tickets can name, with a score for "or better".
CREATE TABLE hw_models (
    id     integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind   text NOT NULL CHECK (kind IN ('cpu', 'gpu')),
    name   text NOT NULL,                          -- RTX 3060 12GB, Ryzen 5 5600
    match_key text NOT NULL,                       -- normalised chip name: 'rtx 3060'
    vram_gb   integer,                             -- gpu only, when the name pins it
    score  integer CHECK (score > 0),              -- NULL = not rankable yet
    source text NOT NULL,                          -- 'tracker', 'tier_list', 'seed', 'admin'
    tracker_used_card_id integer,                  -- used_cards.id in the optional price tracker
    UNIQUE (kind, name)
);

CREATE TABLE settings (
    key   text PRIMARY KEY,
    value text NOT NULL
);
INSERT INTO settings (key, value) VALUES
    ('store_name', 'PC Store'),
    ('fee_percent', '15'),
    ('used_guarantee_days', '30');
