
CREATE TABLE orders (
    id BIGSERIAL PRIMARY KEY,

    order_number VARCHAR(50) NOT NULL UNIQUE,

    customer_user_id BIGINT NOT NULL,

    company_id BIGINT,

    created_by_user_id BIGINT NOT NULL,

    status order_status NOT NULL DEFAULT 'PENDING',

    payment_mode payment_mode NOT NULL,

    payment_status payment_status NOT NULL DEFAULT 'PENDING',

    planned_delivery_date DATE NOT NULL,

    customer_number VARCHAR(50),
    customer_name VARCHAR(255),
    customer_email VARCHAR(255),
    customer_phone VARCHAR(50),

    delivery_address VARCHAR(255) NOT NULL,
    delivery_postal_code VARCHAR(20) NOT NULL,
    delivery_locality VARCHAR(100) NOT NULL,
    delivery_country VARCHAR(100) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_order_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_order_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id)
        ON DELETE SET NULL,

    CONSTRAINT fk_order_created_by
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT
);

