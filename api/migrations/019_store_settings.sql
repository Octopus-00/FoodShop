
CREATE TABLE store_settings (
    id BIGSERIAL PRIMARY KEY,

    timezone VARCHAR(100) NOT NULL,

    company_order_cutoff TIME NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

