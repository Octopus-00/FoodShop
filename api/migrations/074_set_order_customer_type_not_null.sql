-- Contract only after the historical backfill and all writers use customer_type.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM orders WHERE customer_type IS NULL) THEN
        RAISE EXCEPTION 'orders.customer_type contains NULL; complete the historical backfill before Contract';
    END IF;
END $$;

ALTER TABLE orders ALTER COLUMN customer_type SET NOT NULL;
