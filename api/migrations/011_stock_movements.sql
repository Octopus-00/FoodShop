
CREATE TABLE stock_movements (
    id BIGSERIAL PRIMARY KEY,

    product_id BIGINT NOT NULL,

    movement_type stock_movement_type NOT NULL,

    quantity NUMERIC(12,3) NOT NULL,

    quantity_before NUMERIC(12,3) NOT NULL,

    quantity_after NUMERIC(12,3) NOT NULL,

    reason TEXT,

    created_by BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_stock_movement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_stock_movement_user
        FOREIGN KEY (created_by)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_stock_movement_quantity
        CHECK (quantity > 0),

    CONSTRAINT chk_stock_movement_before
        CHECK (quantity_before >= 0),

    CONSTRAINT chk_stock_movement_after
        CHECK (quantity_after >= 0)
);

