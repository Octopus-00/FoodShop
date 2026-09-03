
CREATE TABLE crate_movements (
    id BIGSERIAL PRIMARY KEY,

    customer_user_id BIGINT NOT NULL,

    order_id BIGINT,

    crate_type_id BIGINT NOT NULL,

    movement_type crate_movement_type NOT NULL,

    quantity NUMERIC(12,3) NOT NULL,

    reason TEXT,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_crate_movement_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_crate_movement_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE SET NULL,

    CONSTRAINT fk_crate_movement_type
        FOREIGN KEY (crate_type_id)
        REFERENCES crate_types(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_crate_movement_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_crate_movement_quantity
        CHECK (quantity > 0)
);

