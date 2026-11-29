-- New-PC section: products with parts lists, shop orders.

CREATE TABLE products (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug            text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name            text NOT NULL CHECK (length(btrim(name)) > 0),
    tagline         text NOT NULL DEFAULT '',
    price_cents     integer NOT NULL CHECK (price_cents > 0),
    warranty_months integer NOT NULL DEFAULT 24 CHECK (warranty_months > 0),
    build_days      integer NOT NULL DEFAULT 7 CHECK (build_days > 0),
    active          boolean NOT NULL DEFAULT true,
    photos          jsonb NOT NULL DEFAULT '[]',
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE product_parts (
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    part_id    bigint NOT NULL REFERENCES parts(id),
    qty        integer NOT NULL CHECK (qty > 0),
    PRIMARY KEY (product_id, part_id)
);

CREATE TABLE shop_orders (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          bigint NOT NULL REFERENCES users(id),
    product_id       bigint NOT NULL REFERENCES products(id),
    status           text NOT NULL DEFAULT 'placed' CHECK (status IN ('placed','building','shipped','delivered','cancelled')),
    price_cents      integer NOT NULL CHECK (price_cents > 0),
    ship_name        text NOT NULL,
    ship_line1       text NOT NULL,
    ship_line2       text NOT NULL DEFAULT '',
    ship_city        text NOT NULL,
    ship_province    text NOT NULL,
    ship_postal_code text NOT NULL,
    ship_phone       text NOT NULL DEFAULT '',
    carrier          text NOT NULL DEFAULT 'Canada Post',
    tracking_number  text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    delivered_at     timestamptz
);
CREATE INDEX ix_shop_orders_user ON shop_orders(user_id, created_at DESC);

CREATE TABLE shop_order_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id   bigint NOT NULL REFERENCES shop_orders(id) ON DELETE CASCADE,
    status     text NOT NULL CHECK (status IN ('placed','building','shipped','delivered','cancelled')),
    note       text NOT NULL DEFAULT '',
    user_id    bigint REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_shop_order_events_order ON shop_order_events(order_id, id);

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_shop_order_fk
    FOREIGN KEY (shop_order_id) REFERENCES shop_orders(id);
