
CREATE TABLE refunds (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    order_id BIGINT NOT NULL,

    invoice_id BIGINT,

    amount_cents INTEGER NOT NULL,

    refund_date DATE NOT NULL DEFAULT CURRENT_DATE,

    reason TEXT,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_refund_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_refund_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_refund_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_refund_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_refund_amount
        CHECK (amount_cents > 0)
);

