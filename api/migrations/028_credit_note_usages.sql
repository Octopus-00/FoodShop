
CREATE TABLE credit_note_usages (
    id BIGSERIAL PRIMARY KEY,

    credit_note_id BIGINT NOT NULL,

    invoice_id BIGINT NOT NULL,

    amount_cents INTEGER NOT NULL,

    used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    CONSTRAINT fk_credit_note_usage_credit_note
        FOREIGN KEY (credit_note_id)
        REFERENCES credit_notes(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_credit_note_usage_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_credit_note_usage_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_credit_note_usage_amount
        CHECK (amount_cents > 0)
);

