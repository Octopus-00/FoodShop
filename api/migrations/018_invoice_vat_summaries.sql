
CREATE TABLE invoice_vat_summaries (
    id BIGSERIAL PRIMARY KEY,

    invoice_id BIGINT NOT NULL,

    vat_rate NUMERIC(5,2) NOT NULL,

    taxable_base_cents INTEGER NOT NULL,

    vat_amount_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_invoice_vat_summary_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_invoice_vat_summary_rate
        CHECK (vat_rate >= 0),

    CONSTRAINT chk_invoice_vat_summary_base
        CHECK (taxable_base_cents >= 0),

    CONSTRAINT chk_invoice_vat_summary_amount
        CHECK (vat_amount_cents >= 0),

    CONSTRAINT uq_invoice_vat_summary_rate
        UNIQUE (invoice_id, vat_rate)
);

