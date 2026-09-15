-- FoodShop migration 066: harden the Admin-only Claims foundation.
-- Claims remain intentionally without an HTTP/domain implementation here.

-- Refuse every historical state that cannot be migrated without inventing data.
-- All checks run before destructive DDL so a failure leaves migration 065 intact.
DO $$
DECLARE
    problems TEXT[] := ARRAY[]::TEXT[];
BEGIN
    IF EXISTS (SELECT 1 FROM claims) THEN
        problems := array_append(problems, 'Claim author cannot be reconstructed');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claims AS claim
        JOIN order_items AS item ON item.id = claim.order_item_id
        WHERE item.order_id <> claim.order_id
    ) THEN
        problems := array_append(problems, 'Order/OrderItem mismatch');
    END IF;
    IF EXISTS (SELECT 1 FROM claims WHERE claimed_quantity <= 0) THEN
        problems := array_append(problems, 'non-positive claimed quantity');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claims AS claim
        JOIN order_items AS item ON item.id = claim.order_item_id
        WHERE claim.claimed_quantity > item.quantity
    ) THEN
        problems := array_append(problems, 'claimed quantity exceeds OrderItem quantity');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claims AS claim
        JOIN order_items AS item ON item.id = claim.order_item_id
        WHERE item.product_unit IN ('PIECE', 'BOUTEILLE', 'COLIS')
          AND claim.claimed_quantity <> TRUNC(claim.claimed_quantity)
    ) THEN
        problems := array_append(problems, 'fractional quantity for an integer unit');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claims AS claim
        JOIN order_items AS item ON item.id = claim.order_item_id
        WHERE claim.status IN ('OPEN', 'ACCEPTED')
        GROUP BY item.id, item.quantity
        HAVING SUM(claim.claimed_quantity) > item.quantity
    ) THEN
        problems := array_append(problems, 'OPEN+ACCEPTED quantity exceeds OrderItem quantity');
    END IF;
    IF EXISTS (
        SELECT 1 FROM claims
        WHERE reason = 'OTHER'
          AND (description IS NULL OR BTRIM(description) = '')
    ) THEN
        problems := array_append(problems, 'OTHER Claim without description');
    END IF;
    IF EXISTS (
        SELECT 1 FROM claims
        WHERE (status = 'OPEN' AND (resolved_at IS NOT NULL OR resolved_by_user_id IS NOT NULL))
           OR (status IN ('ACCEPTED', 'REFUSED') AND (resolved_at IS NULL OR resolved_by_user_id IS NULL))
    ) THEN
        problems := array_append(problems, 'Claim status/resolution mismatch');
    END IF;
    IF EXISTS (SELECT 1 FROM claim_outcomes WHERE outcome_type = 'REFUND') THEN
        problems := array_append(problems, 'REFUND Claim outcome exists');
    END IF;
    IF EXISTS (SELECT 1 FROM refunds) THEN
        problems := array_append(problems, 'refund row exists');
    END IF;
    IF EXISTS (
        SELECT 1 FROM claim_outcomes
        WHERE outcome_type NOT IN ('REFUND', 'CREDIT_NOTE', 'REPLACEMENT')
    ) THEN
        problems := array_append(problems, 'invalid Claim outcome');
    END IF;
    IF EXISTS (
        SELECT 1 FROM claim_outcomes
        GROUP BY claim_id
        HAVING COUNT(*) > 1
    ) THEN
        problems := array_append(problems, 'multiple outcomes for one Claim');
    END IF;

    IF cardinality(problems) > 0 THEN
        RAISE EXCEPTION 'migration 066 preflight failed: %', array_to_string(problems, '; ');
    END IF;
END;
$$;

-- A composite parent key guarantees that a Claim line belongs to its Order.
ALTER TABLE order_items
    ADD CONSTRAINT uq_order_items_order_id_id UNIQUE (order_id, id);

ALTER TABLE claims
    DROP CONSTRAINT fk_claim_order_item,
    ADD CONSTRAINT fk_claim_order_item
        FOREIGN KEY (order_id, order_item_id)
        REFERENCES order_items(order_id, id)
        ON DELETE RESTRICT;

-- Claims are created and resolved by Admin users. Role authorization remains in
-- the future Go service; PostgreSQL only guarantees referential integrity.
ALTER TABLE claims
    DROP CONSTRAINT fk_claim_customer,
    DROP COLUMN customer_user_id,
    DROP CONSTRAINT fk_claim_resolved_by;

ALTER TABLE claims
    RENAME COLUMN resolved_by_user_id TO resolved_by_admin_user_id;

ALTER TABLE claims
    ADD COLUMN created_by_admin_user_id BIGINT NOT NULL,
    ADD COLUMN decision_comment TEXT,
    ADD CONSTRAINT fk_claim_created_by_admin
        FOREIGN KEY (created_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_claim_resolved_by_admin
        FOREIGN KEY (resolved_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT;

ALTER TABLE claims
    DROP CONSTRAINT chk_claim_other_description,
    ADD CONSTRAINT chk_claim_description_length
        CHECK (description IS NULL OR CHAR_LENGTH(description) <= 1000),
    ADD CONSTRAINT chk_claim_other_description
        CHECK (
            reason <> 'OTHER'
            OR (description IS NOT NULL AND BTRIM(description) <> '')
        ),
    ADD CONSTRAINT chk_claim_decision_comment_length
        CHECK (decision_comment IS NULL OR CHAR_LENGTH(decision_comment) <= 1000),
    ADD CONSTRAINT chk_claim_status_resolution
        CHECK (
            (
                status = 'OPEN'
                AND resolved_at IS NULL
                AND resolved_by_admin_user_id IS NULL
                AND decision_comment IS NULL
            )
            OR (
                status IN ('ACCEPTED', 'REFUSED')
                AND resolved_at IS NOT NULL
                AND resolved_by_admin_user_id IS NOT NULL
            )
        );

-- The service will write one event in the same transaction as each Claim action.
CREATE TABLE claim_events (
    id BIGSERIAL PRIMARY KEY,
    claim_id BIGINT NOT NULL,
    event_type VARCHAR(20) NOT NULL,
    created_by_admin_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_claim_event_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_claim_event_created_by_admin
        FOREIGN KEY (created_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_claim_event_type
        CHECK (event_type IN ('CREATED', 'ACCEPTED', 'REFUSED'))
);

-- REFUND is removed from the contract. DROP without CASCADE intentionally fails
-- if an unexpected dependent object exists.
DROP TABLE refunds;

ALTER TABLE claim_outcomes
    DROP CONSTRAINT fk_claim_outcome_claim,
    DROP CONSTRAINT fk_claim_outcome_user,
    DROP CONSTRAINT chk_claim_outcome_type,
    DROP CONSTRAINT chk_claim_outcome_amount,
    DROP COLUMN amount_cents;

ALTER TABLE claim_outcomes
    RENAME COLUMN created_by_user_id TO created_by_admin_user_id;

ALTER TABLE claim_outcomes
    ALTER COLUMN created_by_admin_user_id SET NOT NULL,
    ADD CONSTRAINT fk_claim_outcome_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_claim_outcome_created_by_admin
        FOREIGN KEY (created_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT chk_claim_outcome_type
        CHECK (outcome_type IN ('CREDIT_NOTE', 'REPLACEMENT'));

CREATE INDEX idx_claims_order_id
    ON claims (order_id);

CREATE INDEX idx_claims_order_item_status
    ON claims (order_item_id, status);

CREATE INDEX idx_claims_status_created_id
    ON claims (status, created_at DESC, id DESC);

CREATE INDEX idx_claim_events_claim_created_id
    ON claim_events (claim_id, created_at, id);

-- Deliberately service-only in H8-E4/H8-E7: DELIVERED eligibility, unit
-- granularity, cumulative quantities under lock, immutable fields, terminal
-- transitions, audit-event writes, and ACCEPTED/exactly-one-outcome coherence.
