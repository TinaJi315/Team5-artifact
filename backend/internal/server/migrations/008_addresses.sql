-- Address book: each account's saved shipping addresses. Orders copy the address they ship to,
-- so editing or removing an entry here never changes a past order.
CREATE TABLE addresses (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ship_name        text NOT NULL,
    ship_line1       text NOT NULL,
    ship_line2       text NOT NULL DEFAULT '',
    ship_city        text NOT NULL,
    ship_province    text NOT NULL,
    ship_postal_code text NOT NULL,
    ship_phone       text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_addresses_user ON addresses (user_id, id);
