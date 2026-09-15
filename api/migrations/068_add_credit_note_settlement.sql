-- FoodShop migration 068: prepare automatic Credit Note settlement.
-- No historical usage can be reconstructed safely because allocation order,
-- ownership and Invoice totals were not recorded by the audited runtime.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM credit_note_usages) THEN
        RAISE EXCEPTION 'migration 068 preflight failed: historical Credit Note usage exists';
    END IF;
END;
$$;

ALTER TABLE credit_note_usages
    ALTER COLUMN amount_cents TYPE NUMERIC(21,0)
        USING amount_cents::NUMERIC(21,0),
    ADD CONSTRAINT uq_credit_note_usages_credit_note_invoice
        UNIQUE (credit_note_id, invoice_id);

CREATE INDEX idx_credit_note_usages_invoice_id_id
    ON credit_note_usages (invoice_id, id);

ALTER TABLE invoices
    ADD COLUMN credit_applied_cents NUMERIC(21,0) NOT NULL DEFAULT 0,
    ADD COLUMN amount_due_cents NUMERIC(21,0)
        GENERATED ALWAYS AS (total_ttc_cents - credit_applied_cents) STORED,
    ADD CONSTRAINT chk_invoice_credit_applied_non_negative
        CHECK (credit_applied_cents >= 0),
    ADD CONSTRAINT chk_invoice_credit_applied_not_above_total
        CHECK (credit_applied_cents <= total_ttc_cents),
    ADD CONSTRAINT chk_invoice_amount_due_non_negative
        CHECK (amount_due_cents >= 0);

-- PostgreSQL makes a newly added enum value usable only after this migration's
-- transaction commits. This migration deliberately performs no event insert.
ALTER TYPE order_event_type ADD VALUE 'PAYMENT_SETTLED_BY_CREDIT';
