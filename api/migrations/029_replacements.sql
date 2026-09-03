
CREATE TABLE replacements (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    order_id BIGINT NOT NULL,

    order_item_id BIGINT NOT NULL,

    product_id BIGINT,

    product_reference VARCHAR(50),

    product_name VARCHAR(255) NOT NULL,

    claimed_quantity NUMERIC(12,3) NOT NULL,

    replacement_quantity NUMERIC(12,3) NOT NULL,

    replacement_date DATE NOT NULL DEFAULT CURRENT_DATE,

    reason TEXT,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_replacement_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_replacement_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_replacement_order_item
        FOREIGN KEY (order_item_id)
        REFERENCES order_items(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_replacement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,

    CONSTRAINT fk_replacement_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_replacement_claimed_quantity
        CHECK (claimed_quantity > 0),

    CONSTRAINT chk_replacement_quantity
        CHECK (replacement_quantity > 0)
);

