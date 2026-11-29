-- Shop orders read their reserved parts back from stock_movements by shop_order_id.
CREATE INDEX IF NOT EXISTS ix_stock_movements_shop_order ON stock_movements (shop_order_id);
