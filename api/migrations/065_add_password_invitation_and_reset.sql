-- ============================================================
-- FoodShop
-- Migration 065
-- Invitations et réinitialisations de mot de passe
-- ============================================================

ALTER TABLE users
    ALTER COLUMN password_hash DROP NOT NULL,
    ADD COLUMN password_set_at TIMESTAMPTZ NULL,
    ADD CONSTRAINT chk_users_password_state
        CHECK (password_hash IS NOT NULL OR password_set_at IS NULL);

CREATE TYPE password_token_purpose AS ENUM ('INVITATION', 'RESET');

CREATE TABLE user_password_tokens (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    purpose password_token_purpose NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE,
    email_at_issue VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL,
    initiated_by_user_id BIGINT NULL,

    CONSTRAINT fk_user_password_token_user
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_user_password_token_initiator
        FOREIGN KEY (initiated_by_user_id) REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT chk_user_password_token_hash_length
        CHECK (octet_length(token_hash) = 32),
    CONSTRAINT chk_user_password_token_email
        CHECK (email_at_issue <> '' AND email_at_issue = BTRIM(email_at_issue)),
    CONSTRAINT chk_user_password_token_expiration
        CHECK (expires_at > created_at),
    CONSTRAINT chk_user_password_token_consumed_at
        CHECK (consumed_at IS NULL OR consumed_at >= created_at),
    CONSTRAINT chk_user_password_token_revoked_at
        CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    CONSTRAINT chk_user_password_token_terminal_state
        CHECK (consumed_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX idx_user_password_tokens_user_purpose
    ON user_password_tokens (user_id, purpose);
CREATE INDEX idx_user_password_tokens_expires_at
    ON user_password_tokens (expires_at);
CREATE UNIQUE INDEX uq_user_password_tokens_active_purpose
    ON user_password_tokens (user_id, purpose)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;

CREATE TYPE security_event_type AS ENUM (
    'USER_CREATED',
    'PASSWORD_INVITATION_CREATED',
    'PASSWORD_INVITATION_CONSUMED',
    'PASSWORD_RESET_REQUESTED',
    'PASSWORD_RESET_COMPLETED',
    'ADMIN_PASSWORD_RESET_TRIGGERED',
    'TERMINAL_PASSWORD_RESET_TRIGGERED',
    'PASSWORD_CHANGED'
);

CREATE TABLE security_events (
    id BIGSERIAL PRIMARY KEY,
    event_type security_event_type NOT NULL,
    target_user_id BIGINT NOT NULL,
    actor_user_id BIGINT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_security_event_target
        FOREIGN KEY (target_user_id) REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT fk_security_event_actor
        FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE RESTRICT
);

CREATE INDEX idx_security_events_target_created
    ON security_events (target_user_id, created_at DESC);
CREATE INDEX idx_security_events_actor
    ON security_events (actor_user_id) WHERE actor_user_id IS NOT NULL;

CREATE FUNCTION reject_security_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'security_events is append-only'
        USING ERRCODE = 'object_not_in_prerequisite_state';
END;
$$;

CREATE TRIGGER trg_security_events_append_only
BEFORE UPDATE OR DELETE ON security_events
FOR EACH ROW
EXECUTE FUNCTION reject_security_event_mutation();
