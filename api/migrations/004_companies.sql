-- ============================================================
-- FoodShop
-- Migration 004
-- Entreprises
-- ============================================================


CREATE TABLE companies (
    id BIGSERIAL PRIMARY KEY,

    company_name VARCHAR(255) NOT NULL,

    address VARCHAR(255) NOT NULL,
    postal_code VARCHAR(20) NOT NULL,
    locality VARCHAR(100) NOT NULL,
    country VARCHAR(100) NOT NULL,

    phone VARCHAR(50),
    email VARCHAR(255),

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

