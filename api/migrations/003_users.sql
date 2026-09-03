-- ============================================================
-- FoodShop
-- Migration 003
-- Utilisateurs
-- ============================================================


CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,

    customer_number VARCHAR(50) UNIQUE,

    email VARCHAR(255) NOT NULL UNIQUE,

    password_hash TEXT NOT NULL,

    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,

    phone VARCHAR(50),

    customer_type customer_type NOT NULL,
    role user_role NOT NULL,

    address VARCHAR(255),
    postal_code VARCHAR(20),
    locality VARCHAR(100),
    country VARCHAR(100),

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

