
CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,

    reference VARCHAR(50) NOT NULL UNIQUE,

    name VARCHAR(255) NOT NULL,

    detail VARCHAR(255),

    category_id BIGINT NOT NULL,

    subcategory_id BIGINT NOT NULL,

    price_cents INTEGER NOT NULL,

    unit product_unit NOT NULL,

    unit_quantity NUMERIC(12,3),

    unit_content_value NUMERIC(12,3),

    unit_content_unit product_unit,

    weight_kg NUMERIC(12,3),

    origin VARCHAR(100),

    image_path TEXT,

    tva_rate NUMERIC(5,2) NOT NULL,

    minimum_stock NUMERIC(12,3) NOT NULL DEFAULT 0,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_product_category
        FOREIGN KEY (category_id)
        REFERENCES categories(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_product_subcategory
        FOREIGN KEY (subcategory_id)
        REFERENCES subcategories(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_product_price
        CHECK (price_cents >= 0),

    CONSTRAINT chk_product_tva
        CHECK (tva_rate >= 0),

    CONSTRAINT chk_product_minimum_stock
        CHECK (minimum_stock >= 0),

    CONSTRAINT chk_product_weight
        CHECK (weight_kg IS NULL OR weight_kg >= 0)
);

