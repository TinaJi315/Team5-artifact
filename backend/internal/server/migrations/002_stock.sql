-- New-PC section: parts stock, suppliers, purchase orders, stock log.

CREATE TABLE parts (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL CHECK (length(btrim(name)) > 0),
    category    text NOT NULL CHECK (category IN ('cpu','gpu','ram','storage','motherboard','psu','case','cooler','other')),
    hw_model_id integer REFERENCES hw_models(id),
    sku         text UNIQUE,
    on_hand     integer NOT NULL DEFAULT 0 CHECK (on_hand >= 0),
    reserved    integer NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    low_level   integer NOT NULL DEFAULT 2 CHECK (low_level >= 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (hw_model_id IS NULL OR category IN ('cpu','gpu'))
);

CREATE TABLE suppliers (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    text NOT NULL UNIQUE CHECK (length(btrim(name)) > 0),
    contact text NOT NULL DEFAULT '',
    notes   text NOT NULL DEFAULT ''
);

CREATE TABLE supplier_parts (
    supplier_id bigint NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
    part_id     bigint NOT NULL REFERENCES parts(id) ON DELETE CASCADE,
    price_cents integer NOT NULL CHECK (price_cents > 0),
    lead_days   integer NOT NULL CHECK (lead_days >= 0),
    PRIMARY KEY (supplier_id, part_id)
);

CREATE TABLE purchase_orders (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    supplier_id bigint NOT NULL REFERENCES suppliers(id),
    status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','ordered','received','cancelled')),
    note        text NOT NULL DEFAULT '',
    created_by  bigint REFERENCES users(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    ordered_at  timestamptz,
    received_at timestamptz
);

CREATE TABLE purchase_order_lines (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    po_id           bigint NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    part_id         bigint NOT NULL REFERENCES parts(id),
    qty             integer NOT NULL CHECK (qty > 0),
    unit_cost_cents integer NOT NULL CHECK (unit_cost_cents > 0),
    qty_received    integer NOT NULL DEFAULT 0 CHECK (qty_received >= 0 AND qty_received <= qty)
);
CREATE INDEX ix_po_lines_po ON purchase_order_lines(po_id);

-- shop_order_id gets its foreign key in 003_shop.sql.
CREATE TABLE stock_movements (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    part_id       bigint NOT NULL REFERENCES parts(id),
    kind          text NOT NULL CHECK (kind IN ('received','reserved','released','consumed','adjusted')),
    d_on_hand     integer NOT NULL DEFAULT 0,
    d_reserved    integer NOT NULL DEFAULT 0,
    reason        text NOT NULL DEFAULT '',
    user_id       bigint REFERENCES users(id),
    shop_order_id bigint,
    po_line_id    bigint REFERENCES purchase_order_lines(id),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_stock_movements_part ON stock_movements(part_id, created_at DESC);
