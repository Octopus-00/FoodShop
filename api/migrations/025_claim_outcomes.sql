
CREATE TABLE claim_outcomes (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    outcome_type VARCHAR(30) NOT NULL,

    amount_cents INTEGER,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    CONSTRAINT fk_claim_outcome_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_claim_outcome_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_claim_outcome_type
        CHECK (
            outcome_type IN (
                'REFUND',
                'CREDIT_NOTE',
                'REPLACEMENT'
            )
        ),

    CONSTRAINT chk_claim_outcome_amount
        CHECK (
            amount_cents IS NULL
            OR amount_cents >= 0
        )
);

