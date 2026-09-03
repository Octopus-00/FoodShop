
CREATE TABLE invoices (
    id BIGSERIAL PRIMARY KEY,

    invoice_number VARCHAR(50) NOT NULL UNIQUE,

    order_id BIGINT NOT NULL UNIQUE,

    invoice_date DATE NOT NULL DEFAULT CURRENT_DATE,

    customer_number VARCHAR(50),
    customer_name VARCHAR(255) NOT NULL,
    customer_email VARCHAR(255),
    customer_phone VARCHAR(50),

    billing_address VARCHAR(255) NOT NULL,
    billing_postal_code VARCHAR(20) NOT NULL,
    billing_locality VARCHAR(100) NOT NULL,
    billing_country VARCHAR(100) NOT NULL,

    total_ht_cents INTEGER NOT NULL DEFAULT 0,

    total_vat_cents INTEGER NOT NULL DEFAULT 0,

    total_ttc_cents INTEGER NOT NULL DEFAULT 0,

    pdf_path TEXT,

    locked BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_invoice_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_invoice_total_ht
        CHECK (total_ht_cents >= 0),

    CONSTRAINT chk_invoice_total_vat
        CHECK (total_vat_cents >= 0),

    CONSTRAINT chk_invoice_total_ttc
        CHECK (total_ttc_cents >= 0)
);

