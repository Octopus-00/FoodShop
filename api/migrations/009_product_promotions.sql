
CREATE TABLE product_promotions (
    id BIGSERIAL PRIMARY KEY,

    product_id BIGINT NOT NULL,

    promotional_price_cents INTEGER NOT NULL,

    starts_at TIMESTAMPTZ,

    ends_at TIMESTAMPTZ,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_promotion_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_promotion_price
        CHECK (promotional_price_cents >= 0),

    CONSTRAINT chk_promotion_dates
        CHECK (
            ends_at IS NULL
            OR starts_at IS NULL
            OR ends_at >= starts_at
        )
);

