-- Migration 076 : fondation durable de l'idempotence des imports Products V2.
-- La table conserve uniquement l'identité de l'Admin, la clé, l'empreinte du
-- document et le résultat minimal nécessaire à un replay. Le document source
-- et les client_id d'import ne sont jamais persistés.

CREATE TABLE product_import_executions (
    id BIGSERIAL PRIMARY KEY,
    admin_user_id BIGINT NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_sha256 BYTEA NOT NULL,
    schema_version INTEGER NOT NULL,
    result_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_product_import_execution_admin
        FOREIGN KEY (admin_user_id)
        REFERENCES users (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT uq_product_import_execution_admin_key
        UNIQUE (admin_user_id, idempotency_key),

    CONSTRAINT chk_product_import_execution_key
        CHECK (
            idempotency_key COLLATE "C" ~ '^[!-~]+$'
            AND OCTET_LENGTH(idempotency_key) BETWEEN 1 AND 128
        ),

    CONSTRAINT chk_product_import_execution_hash
        CHECK (OCTET_LENGTH(request_sha256) = 32),

    CONSTRAINT chk_product_import_execution_schema_version
        CHECK (schema_version > 0),

    CONSTRAINT chk_product_import_execution_result
        CHECK (JSONB_TYPEOF(result_json) = 'object')
);
