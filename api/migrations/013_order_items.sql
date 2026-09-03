
CREATE TABLE order_items (
    id BIGSERIAL PRIMARY KEY,

    order_id BIGINT NOT NULL,

    product_id BIGINT,

    product_reference VARCHAR(50),
    product_name VARCHAR(255) NOT NULL,
    product_detail VARCHAR(255),

    quantity NUMERIC(12,3) NOT NULL,

    unit_price_cents INTEGER NOT NULL,

    line_total_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_order_item_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_order_item_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_order_item_quantity
        CHECK (quantity > 0),

    CONSTRAINT chk_order_item_unit_price
        CHECK (unit_price_cents >= 0),

    CONSTRAINT chk_order_item_line_total
        CHECK (line_total_cents >= 0)
);

