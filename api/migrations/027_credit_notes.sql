
CREATE TABLE credit_notes (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    order_id BIGINT NOT NULL,

    invoice_id BIGINT,

    initial_amount_cents INTEGER NOT NULL,

    remaining_amount_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    CONSTRAINT fk_credit_note_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_credit_note_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_credit_note_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_credit_note_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_credit_note_initial_amount
        CHECK (initial_amount_cents > 0),

    CONSTRAINT chk_credit_note_remaining_amount
        CHECK (remaining_amount_cents >= 0),

    CONSTRAINT chk_credit_note_remaining_lte_initial
        CHECK (remaining_amount_cents <= initial_amount_cents)
);

