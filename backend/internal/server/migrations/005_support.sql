-- Support forum for customers, sellers and staff. Threads are shared on purpose: one fix helps every owner.
CREATE TABLE support_threads (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         bigint NOT NULL REFERENCES users(id),
    category        text NOT NULL CHECK (category IN ('tech','warranty','order','consignment')),
    title           text NOT NULL,
    body            text NOT NULL,
    status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open','contacted','solved')),
    solved_reply_id bigint,
    shop_order_id   bigint REFERENCES shop_orders(id),
    used_order_id   bigint REFERENCES used_orders(id),
    consignment_id  bigint REFERENCES consignments(id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(shop_order_id, used_order_id, consignment_id) <= 1)
);
CREATE INDEX ix_support_threads_updated ON support_threads(updated_at DESC);

CREATE TABLE support_replies (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    thread_id  bigint NOT NULL REFERENCES support_threads(id) ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users(id),
    body       text NOT NULL,
    is_staff   boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_support_replies_thread ON support_replies(thread_id, id);

ALTER TABLE support_threads ADD FOREIGN KEY (solved_reply_id) REFERENCES support_replies(id);
