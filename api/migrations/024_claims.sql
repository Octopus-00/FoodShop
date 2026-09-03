
CREATE TABLE claims (
    id BIGSERIAL PRIMARY KEY,

    order_id BIGINT NOT NULL,

    order_item_id BIGINT NOT NULL,

    customer_user_id BIGINT NOT NULL,

    reason claim_reason NOT NULL,

    description TEXT,

    status claim_status NOT NULL DEFAULT 'OPEN',

    claimed_quantity NUMERIC(12,3) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    resolved_at TIMESTAMPTZ,

    resolved_by_user_id BIGINT,

    CONSTRAINT fk_claim_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_claim_order_item
        FOREIGN KEY (order_item_id)
        REFERENCES order_items(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_claim_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_claim_resolved_by
        FOREIGN KEY (resolved_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_claim_quantity
        CHECK (claimed_quantity > 0),

    CONSTRAINT chk_claim_other_description
        CHECK (
            reason <> 'OTHER'
            OR (
                description IS NOT NULL
                AND LENGTH(TRIM(description)) > 0
            )
        )
);

