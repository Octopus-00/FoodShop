-- ============================================================
-- FoodShop
-- Migration 006
-- Catégories
-- ============================================================


CREATE TABLE categories (
    id BIGSERIAL PRIMARY KEY,

    name VARCHAR(255) NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

