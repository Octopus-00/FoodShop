
CREATE TABLE invoice_items (
    id BIGSERIAL PRIMARY KEY,

    invoice_id BIGINT NOT NULL,

    product_id BIGINT,

    tax_category_id BIGINT,

    product_reference VARCHAR(50),
    product_name VARCHAR(255) NOT NULL,
    product_detail VARCHAR(255),
    origin VARCHAR(100),

    quantity NUMERIC(12,3) NOT NULL,

    unit_price_cents INTEGER NOT NULL,

    vat_rate NUMERIC(5,2) NOT NULL,

    total_ht_cents INTEGER NOT NULL,

    total_vat_cents INTEGER NOT NULL,

    total_ttc_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_invoice_item_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_invoice_item_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,

    CONSTRAINT fk_invoice_item_tax_category
        FOREIGN KEY (tax_category_id)
        REFERENCES tax_categories(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_invoice_item_quantity
        CHECK (quantity > 0),

    CONSTRAINT chk_invoice_item_unit_price
        CHECK (unit_price_cents >= 0),

    CONSTRAINT chk_invoice_item_vat_rate
        CHECK (vat_rate >= 0),

    CONSTRAINT chk_invoice_item_total_ht
        CHECK (total_ht_cents >= 0),

    CONSTRAINT chk_invoice_item_total_vat
        CHECK (total_vat_cents >= 0),

    CONSTRAINT chk_invoice_item_total_ttc
        CHECK (total_ttc_cents >= 0)
);

