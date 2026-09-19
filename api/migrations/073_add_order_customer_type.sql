-- Expand only: preserve historical orders as NULL until the proven backfill.
ALTER TABLE orders ADD COLUMN customer_type customer_type;
