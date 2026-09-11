-- ============================================================
-- FoodShop
-- Migration 064
-- Politique d'arrondi cash du total TTC
-- ============================================================

-- Refuser un historique déjà incohérent plutôt que de le réinterpréter.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM orders
        WHERE total_ttc_cents <> total_ht_cents + total_vat_cents
    ) THEN
        RAISE EXCEPTION 'migration 064: inconsistent historical order totals';
    END IF;
    IF EXISTS (
        SELECT 1 FROM invoices
        WHERE total_ttc_cents <> total_ht_cents + total_vat_cents
    ) THEN
        RAISE EXCEPTION 'migration 064: inconsistent historical invoice totals';
    END IF;
END;
$$;

ALTER TABLE orders
    ADD COLUMN total_ttc_rounding_policy TEXT,
    ADD COLUMN cash_rounding_cents SMALLINT;

ALTER TABLE invoices
    ADD COLUMN total_ttc_rounding_policy TEXT,
    ADD COLUMN cash_rounding_cents SMALLINT;

-- Les valeurs existantes restent des faits historiques. Aucun montant n'est
-- recalculé : leur TTC est la somme au centime connue avant cette migration.
UPDATE orders
SET total_ttc_rounding_policy = 'CENT', cash_rounding_cents = 0;

UPDATE invoices
SET total_ttc_rounding_policy = 'CENT', cash_rounding_cents = 0;

ALTER TABLE orders
    ALTER COLUMN total_ttc_rounding_policy SET NOT NULL,
    ALTER COLUMN cash_rounding_cents SET NOT NULL,
    ADD CONSTRAINT chk_orders_total_ttc_rounding_policy
        CHECK (total_ttc_rounding_policy IN ('CENT', 'CASH_0_05')),
    ADD CONSTRAINT chk_orders_cash_rounding_range
        CHECK (cash_rounding_cents BETWEEN -2 AND 2),
    DROP CONSTRAINT chk_orders_total_ttc_coherence,
    ADD CONSTRAINT chk_orders_total_ttc_coherence CHECK (
        cash_rounding_cents = total_ttc_cents - total_ht_cents - total_vat_cents
        AND (
            (total_ttc_rounding_policy = 'CENT'
                AND cash_rounding_cents = 0
                AND total_ttc_cents = total_ht_cents + total_vat_cents)
            OR
            (total_ttc_rounding_policy = 'CASH_0_05'
                AND total_ttc_cents = ROUND((total_ht_cents + total_vat_cents) / 5, 0) * 5)
        )
    );

ALTER TABLE invoices
    ALTER COLUMN total_ttc_rounding_policy SET NOT NULL,
    ALTER COLUMN cash_rounding_cents SET NOT NULL,
    ADD CONSTRAINT chk_invoices_total_ttc_rounding_policy
        CHECK (total_ttc_rounding_policy IN ('CENT', 'CASH_0_05')),
    ADD CONSTRAINT chk_invoices_cash_rounding_range
        CHECK (cash_rounding_cents BETWEEN -2 AND 2),
    DROP CONSTRAINT chk_invoice_total_coherence,
    ADD CONSTRAINT chk_invoice_total_coherence CHECK (
        cash_rounding_cents = total_ttc_cents - total_ht_cents - total_vat_cents
        AND (
            (total_ttc_rounding_policy = 'CENT'
                AND cash_rounding_cents = 0
                AND total_ttc_cents = total_ht_cents + total_vat_cents)
            OR
            (total_ttc_rounding_policy = 'CASH_0_05'
                AND total_ttc_cents = ROUND((total_ht_cents + total_vat_cents) / 5, 0) * 5)
        )
    );
