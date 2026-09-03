-- ============================================================
-- FoodShop
-- Migration 005
-- Autorisations employés ↔ entreprises
-- ============================================================


CREATE TABLE company_employee_permissions (
    id BIGSERIAL PRIMARY KEY,

    company_id BIGINT NOT NULL,
    employee_user_id BIGINT NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_permission_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_permission_employee
        FOREIGN KEY (employee_user_id)
        REFERENCES users(id)
        ON DELETE CASCADE,

    CONSTRAINT uq_company_employee
        UNIQUE (company_id, employee_user_id)
);

