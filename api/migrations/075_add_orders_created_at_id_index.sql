-- Chronological Admin Orders listing and keyset navigation.
-- The migration runner executes this statement in a transaction.
CREATE INDEX idx_orders_created_at_id
    ON orders (created_at DESC, id DESC);
