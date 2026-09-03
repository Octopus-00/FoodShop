-- ============================================================
-- FoodShop
-- Migration 002
-- Types PostgreSQL
-- ============================================================


CREATE TYPE customer_type AS ENUM (
    'INDIVIDUAL',
    'COMPANY'
);

CREATE TYPE user_role AS ENUM (
    'USER',
    'EMPLOYEE',
    'ADMIN'
);

CREATE TYPE order_status AS ENUM (
    'PENDING',
    'VALIDATED',
    'PREPARATION',
    'DELIVERY',
    'DELIVERED',
    'CANCELLED'
);

CREATE TYPE payment_mode AS ENUM (
    'INVOICE',
    'DELIVERY'
);

CREATE TYPE payment_status AS ENUM (
    'PENDING',
    'PAID',
    'OVERDUE'
);

CREATE TYPE product_unit AS ENUM (
    'KG',
    'G',
    'L',
    'ML',
    'PIECE',
    'BOUTEILLE',
    'COLIS'
);

CREATE TYPE stock_movement_type AS ENUM (
    'RECEIPT',
    'SALE',
    'ADJUSTMENT',
    'LOSS',
    'RETURN'
);

CREATE TYPE order_event_type AS ENUM (
    'CREATED',
    'VALIDATED',
    'PREPARATION_STARTED',
    'DELIVERY_STARTED',
    'DELIVERED',
    'CANCELLED'
);

CREATE TYPE claim_reason AS ENUM (
    'MISSING_PRODUCT',
    'WRONG_PRODUCT',
    'QUALITY_PROBLEM',
    'WEIGHT_PROBLEM',
    'DAMAGED_PRODUCT',
    'OTHER'
);

CREATE TYPE claim_status AS ENUM (
    'OPEN',
    'ACCEPTED',
    'REFUSED'
);

CREATE TYPE crate_movement_type AS ENUM (
    'DELIVERED',
    'RECEIVED',
    'ADJUSTMENT'
);

