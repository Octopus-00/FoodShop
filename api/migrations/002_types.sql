-- Lecture pédagogique — vocabulaire métier partagé par les tables suivantes.
-- Aucune table préalable requise ; 001 ne crée actuellement aucune extension.
-- CREATE TYPE nom AS ENUM définit un type limité aux libellés entre apostrophes.
-- Les virgules séparent les libellés ; leur casse et leur orthographe font partie des valeurs.
-- Un enum limite les valeurs possibles, pas les transitions entre ces valeurs.
-- ============================================================
-- FoodShop
-- Migration 002
-- Types PostgreSQL
-- ============================================================


-- Catégorie de client utilisée par users (003).
CREATE TYPE customer_type AS ENUM (
    'INDIVIDUAL',
    'COMPANY'
);

-- Rôle utilisateur utilisé par users (003).
CREATE TYPE user_role AS ENUM (
    'USER',
    'EMPLOYEE',
    'ADMIN'
);

-- États de commande utilisés par orders (012).
CREATE TYPE order_status AS ENUM (
    'PENDING',
    'VALIDATED',
    'PREPARATION',
    'DELIVERY',
    'DELIVERED',
    'CANCELLED'
);

-- Modes de paiement utilisés par orders (012).
CREATE TYPE payment_mode AS ENUM (
    'INVOICE',
    'DELIVERY'
);

-- États de paiement utilisés par orders (012).
CREATE TYPE payment_status AS ENUM (
    'PENDING',
    'PAID',
    'OVERDUE'
);

-- Unités utilisées par products (008).
CREATE TYPE product_unit AS ENUM (
    'KG',
    'G',
    'L',
    'ML',
    'PIECE',
    'BOUTEILLE',
    'COLIS'
);

-- Natures de mouvements utilisées par stock_movements (011).
CREATE TYPE stock_movement_type AS ENUM (
    'RECEIPT',
    'SALE',
    'ADJUSTMENT',
    'LOSS',
    'RETURN'
);

-- Événements utilisés par order_events (014).
CREATE TYPE order_event_type AS ENUM (
    'CREATED',
    'VALIDATED',
    'PREPARATION_STARTED',
    'DELIVERY_STARTED',
    'DELIVERED',
    'CANCELLED'
);

-- Motifs utilisés par claims (024).
CREATE TYPE claim_reason AS ENUM (
    'MISSING_PRODUCT',
    'WRONG_PRODUCT',
    'QUALITY_PROBLEM',
    'WEIGHT_PROBLEM',
    'DAMAGED_PRODUCT',
    'OTHER'
);

-- États de réclamation utilisés par claims (024).
CREATE TYPE claim_status AS ENUM (
    'OPEN',
    'ACCEPTED',
    'REFUSED'
);

-- Natures de mouvements de caisses utilisées par crate_movements (023).
CREATE TYPE crate_movement_type AS ENUM (
    'DELIVERED',
    'RECEIVED',
    'ADJUSTMENT'
);

