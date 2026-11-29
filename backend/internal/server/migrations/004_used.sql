-- Second-hand section: consignments (sellers' PCs we test, price and list for them).
-- Tasks 5 and 6 add buy tickets, matches, used orders and returns below.

CREATE TABLE consignments (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    seller_id           bigint NOT NULL REFERENCES users(id),
    status              text NOT NULL DEFAULT 'applied' CHECK (status IN ('applied','rejected','accepted_for_intake',
                            'received','testing','tested','price_proposed','countered','listed','reserved','sold',
                            'payout_recorded','return_requested','returned')),
    description         text NOT NULL CHECK (length(btrim(description)) > 0),  -- seller's claim, never shown to buyers
    city                text NOT NULL,
    handoff             text NOT NULL CHECK (handoff IN ('dropoff','ship')),
    phone               text NOT NULL,
    review_note         text NOT NULL DEFAULT '',     -- why rejected
    intake_instructions text NOT NULL DEFAULT '',     -- where/when to drop off or ship
    received_at         timestamptz,
    arrival_condition   text NOT NULL DEFAULT '',
    -- staff-tested specs (the only specs buyers see)
    cpu_id              integer REFERENCES hw_models(id),
    gpu_id              integer REFERENCES hw_models(id),
    ram_gb              integer CHECK (ram_gb > 0),
    storage_gb          integer CHECK (storage_gb > 0),
    grade               text CHECK (grade IN ('A','B','C')),
    condition_notes     text NOT NULL DEFAULT '',
    tests               jsonb NOT NULL DEFAULT '{}',  -- {boots: {pass, note}, …, wifi: null when not present}
    -- price
    proposed_cents      integer CHECK (proposed_cents > 0),
    counter_cents       integer CHECK (counter_cents > 0),
    counter_used        boolean NOT NULL DEFAULT false,
    final_cents         integer CHECK (final_cents > 0),
    fee_percent         integer CHECK (fee_percent BETWEEN 0 AND 100),  -- frozen when listed
    listed_at           timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_consignments_seller ON consignments(seller_id, created_at DESC);
CREATE INDEX ix_consignments_status ON consignments(status, updated_at DESC);

CREATE TABLE consignment_files (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    consignment_id bigint NOT NULL REFERENCES consignments(id) ON DELETE CASCADE,
    slot           text NOT NULL CHECK (slot IN ('seller_photo','photo_front','photo_side','photo_inside','photo_ports',
                       'test_cpu','test_gpu','test_benchmark')),
    path           text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_consignment_files_consignment ON consignment_files(consignment_id, id);
-- seller_photo may repeat; staff slots hold one file each
CREATE UNIQUE INDEX ux_consignment_files_slot ON consignment_files(consignment_id, slot) WHERE slot <> 'seller_photo';

CREATE TABLE consignment_events (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    consignment_id bigint NOT NULL REFERENCES consignments(id) ON DELETE CASCADE,
    status         text NOT NULL CHECK (status IN ('applied','rejected','accepted_for_intake',
                       'received','testing','tested','price_proposed','countered','listed','reserved','sold',
                       'payout_recorded','return_requested','returned')),
    note           text NOT NULL DEFAULT '',
    user_id        bigint REFERENCES users(id),       -- NULL = system step
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_consignment_events_consignment ON consignment_events(consignment_id, id);

-- Buy tickets: what a buyer wants; matched against listed consignments.
CREATE TABLE buy_tickets (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        bigint NOT NULL REFERENCES users(id),
    min_cpu_id     integer NOT NULL REFERENCES hw_models(id),
    min_gpu_id     integer NOT NULL REFERENCES hw_models(id),
    min_ram_gb     integer NOT NULL CHECK (min_ram_gb > 0),
    min_storage_gb integer NOT NULL CHECK (min_storage_gb > 0),
    max_cents      integer NOT NULL CHECK (max_cents > 0),
    status         text NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_buy_tickets_user ON buy_tickets(user_id, id DESC);

-- one row per (ticket, consignment) pair ever matched; the buyer is notified only when the row is new
CREATE TABLE ticket_matches (
    ticket_id      bigint NOT NULL REFERENCES buy_tickets(id) ON DELETE CASCADE,
    consignment_id bigint NOT NULL REFERENCES consignments(id) ON DELETE CASCADE,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, consignment_id)
);

-- Used orders: a buyer orders one listed consignment. Own table and statuses, never shop_orders.
CREATE TABLE used_orders (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          bigint NOT NULL REFERENCES users(id),
    consignment_id   bigint NOT NULL REFERENCES consignments(id),
    status           text NOT NULL DEFAULT 'placed' CHECK (status IN ('placed','shipped','delivered','return_requested',
                         'return_approved','returned','cancelled')),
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
    delivered_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_used_orders_user ON used_orders(user_id, created_at DESC);
-- at most one live order per consignment
CREATE UNIQUE INDEX ux_used_orders_live ON used_orders(consignment_id) WHERE status NOT IN ('cancelled','returned');

CREATE TABLE used_order_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id   bigint NOT NULL REFERENCES used_orders(id) ON DELETE CASCADE,
    status     text NOT NULL CHECK (status IN ('placed','shipped','delivered','return_requested',
                   'return_approved','returned','cancelled')),
    note       text NOT NULL DEFAULT '',
    user_id    bigint REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_used_order_events_order ON used_order_events(order_id, id);

-- "Not as described" returns: one per order.
CREATE TABLE used_returns (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id      bigint NOT NULL UNIQUE REFERENCES used_orders(id) ON DELETE CASCADE,
    reason        text NOT NULL CHECK (length(btrim(reason)) BETWEEN 10 AND 2000),
    photos        jsonb NOT NULL DEFAULT '[]',
    decision      text NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending','approved','denied')),
    decision_note text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    decided_at    timestamptz
);

-- payout to the seller: a record only, no money moves
ALTER TABLE consignments
    ADD COLUMN payout_cents       integer CHECK (payout_cents >= 0),
    ADD COLUMN payout_recorded_at timestamptz;
