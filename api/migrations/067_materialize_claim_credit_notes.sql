-- FoodShop migration 067: materialize granted CREDIT_NOTE outcomes.
-- Credit Notes are reconstructed only from immutable OrderItem snapshots. Their
-- future consumption remains outside this migration.

-- Reject every state that cannot be reconstructed without inventing an owner,
-- source Invoice, Admin author, timestamp, or monetary amount. This block runs
-- before any persistent DDL.
DO $$
DECLARE
    problems TEXT[] := ARRAY[]::TEXT[];
BEGIN
    IF EXISTS (SELECT 1 FROM credit_note_usages) THEN
        problems := array_append(problems, 'historical Credit Note usage exists');
    END IF;
    IF EXISTS (SELECT 1 FROM credit_notes) THEN
        problems := array_append(problems, 'historical Credit Note exists');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (
              claim.id IS NULL
              OR claim.status <> 'ACCEPTED'
              OR claim.resolved_at IS NULL
              OR claim.resolved_by_admin_user_id IS NULL
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome belongs to an invalid Claim');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (
              outcome.created_by_admin_user_id <> claim.resolved_by_admin_user_id
              OR outcome.created_at <> claim.resolved_at
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome differs from Claim resolution');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (
              (SELECT COUNT(*) FROM claim_events AS event
               WHERE event.claim_id = claim.id AND event.event_type = 'ACCEPTED') <> 1
              OR NOT EXISTS (
                  SELECT 1
                  FROM claim_events AS event
                  WHERE event.claim_id = claim.id
                    AND event.event_type = 'ACCEPTED'
                    AND event.created_by_admin_user_id = outcome.created_by_admin_user_id
                    AND event.created_at = outcome.created_at
              )
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has no coherent ACCEPTED event');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        LEFT JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN order_items AS item
          ON item.order_id = claim.order_id AND item.id = claim.order_item_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (customer_order.id IS NULL OR item.id IS NULL)
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has no coherent Order and OrderItem');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN order_items AS item
          ON item.order_id = claim.order_id AND item.id = claim.order_item_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (
              claim.claimed_quantity <= 0
              OR claim.claimed_quantity > item.quantity
              OR item.unit_price_cents <= 0
              OR item.vat_rate < 0
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has invalid historical financial data');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        LEFT JOIN invoices AS invoice ON invoice.order_id = claim.order_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND invoice.id IS NULL
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has no source Invoice');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN users AS owner ON owner.id = customer_order.customer_user_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND customer_order.company_id IS NULL
          AND (
              owner.id IS NULL
              OR owner.role <> 'USER'
              OR owner.customer_type <> 'INDIVIDUAL'
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has an invalid Individual owner');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN companies AS company ON company.id = customer_order.company_id
        LEFT JOIN users AS owner ON owner.id = customer_order.customer_user_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND customer_order.company_id IS NOT NULL
          AND (
              company.id IS NULL
              OR company.main_account_user_id <> customer_order.customer_user_id
              OR owner.id IS NULL
              OR owner.role <> 'USER'
              OR owner.customer_type <> 'COMPANY'
          )
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has an invalid Company owner');
    END IF;
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN users AS author ON author.id = outcome.created_by_admin_user_id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
          AND (author.id IS NULL OR author.role <> 'ADMIN')
    ) THEN
        problems := array_append(problems, 'CREDIT_NOTE outcome has an invalid Admin author');
    END IF;

    IF cardinality(problems) > 0 THEN
        RAISE EXCEPTION 'migration 067 preflight failed: %', array_to_string(problems, '; ');
    END IF;
END;
$$;

-- Stage every existing granted Credit Note in a deterministic order. PostgreSQL
-- NUMERIC ROUND matches the positive half-up rules used by FoodShop Money.
CREATE TEMP TABLE credit_note_backfill
ON COMMIT DROP
AS
WITH ordered_credit_outcomes AS (
    SELECT
        outcome.id AS claim_outcome_id,
        outcome.outcome_type,
        outcome.created_by_admin_user_id,
        outcome.created_at,
        claim.id AS claim_id,
        claim.order_id,
        claim.order_item_id,
        claim.claimed_quantity,
        item.unit_price_cents,
        item.vat_rate,
        invoice.id AS source_invoice_id,
        CASE WHEN customer_order.company_id IS NULL
            THEN customer_order.customer_user_id
        END AS owner_user_id,
        customer_order.company_id AS owner_company_id,
        SUM(claim.claimed_quantity) OVER (
            PARTITION BY claim.order_item_id
            ORDER BY claim.resolved_at, claim.id
            ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
        ) AS cumulative_after
    FROM claim_outcomes AS outcome
    JOIN claims AS claim ON claim.id = outcome.claim_id
    JOIN orders AS customer_order ON customer_order.id = claim.order_id
    JOIN order_items AS item
      ON item.order_id = claim.order_id AND item.id = claim.order_item_id
    JOIN invoices AS invoice ON invoice.order_id = claim.order_id
    WHERE outcome.outcome_type = 'CREDIT_NOTE'
      AND claim.status = 'ACCEPTED'
)
SELECT
    claim_outcome_id,
    outcome_type,
    created_by_admin_user_id,
    created_at,
    claim_id,
    order_id,
    order_item_id,
    claimed_quantity,
    unit_price_cents,
    vat_rate,
    source_invoice_id,
    owner_user_id,
    owner_company_id,
    cumulative_after - claimed_quantity AS cumulative_before,
    cumulative_after,
    (
        ROUND(cumulative_after * unit_price_cents, 0)
        + ROUND(cumulative_after * unit_price_cents * vat_rate / 100, 0)
    ) - (
        ROUND((cumulative_after - claimed_quantity) * unit_price_cents, 0)
        + ROUND(
            (cumulative_after - claimed_quantity) * unit_price_cents * vat_rate / 100,
            0
        )
    ) AS initial_amount_cents
FROM ordered_credit_outcomes;

DO $$
DECLARE
    problems TEXT[] := ARRAY[]::TEXT[];
BEGIN
    IF EXISTS (
        SELECT 1 FROM credit_note_backfill
        WHERE initial_amount_cents <= 0
    ) THEN
        problems := array_append(problems, 'reconstructed Credit Note amount is not positive');
    END IF;
    IF EXISTS (
        SELECT 1 FROM credit_note_backfill
        WHERE initial_amount_cents > 999999999999999999999::NUMERIC
    ) THEN
        problems := array_append(problems, 'reconstructed Credit Note amount exceeds NUMERIC(21,0)');
    END IF;
    IF (SELECT COUNT(*) FROM credit_note_backfill) <>
       (SELECT COUNT(*) FROM claim_outcomes WHERE outcome_type = 'CREDIT_NOTE') THEN
        problems := array_append(problems, 'not every CREDIT_NOTE outcome can be reconstructed');
    END IF;

    IF cardinality(problems) > 0 THEN
        RAISE EXCEPTION 'migration 067 preflight failed: %', array_to_string(problems, '; ');
    END IF;
END;
$$;

ALTER TABLE claim_outcomes
    ADD CONSTRAINT uq_claim_outcome_id_type UNIQUE (id, outcome_type);

ALTER TABLE credit_notes
    ALTER COLUMN initial_amount_cents TYPE NUMERIC(21,0)
        USING initial_amount_cents::NUMERIC(21,0),
    ALTER COLUMN remaining_amount_cents TYPE NUMERIC(21,0)
        USING remaining_amount_cents::NUMERIC(21,0);

ALTER TABLE credit_notes
    RENAME COLUMN invoice_id TO source_invoice_id;

ALTER TABLE credit_notes
    RENAME COLUMN created_by_user_id TO created_by_admin_user_id;

ALTER TABLE credit_notes
    ADD COLUMN claim_outcome_id BIGINT,
    ADD COLUMN outcome_type VARCHAR(30),
    ADD COLUMN owner_user_id BIGINT,
    ADD COLUMN owner_company_id BIGINT;

-- claim_id and order_id remain present here because their historical NOT NULL and
-- FK constraints still protect the transitional insert.
INSERT INTO credit_notes (
    claim_id,
    order_id,
    source_invoice_id,
    initial_amount_cents,
    remaining_amount_cents,
    created_at,
    created_by_admin_user_id,
    claim_outcome_id,
    outcome_type,
    owner_user_id,
    owner_company_id
)
SELECT
    claim_id,
    order_id,
    source_invoice_id,
    initial_amount_cents,
    initial_amount_cents,
    created_at,
    created_by_admin_user_id,
    claim_outcome_id,
    outcome_type,
    owner_user_id,
    owner_company_id
FROM credit_note_backfill
ORDER BY created_at, claim_id;

DO $$
BEGIN
    IF (SELECT COUNT(*) FROM credit_notes) <>
       (SELECT COUNT(*) FROM credit_note_backfill) THEN
        RAISE EXCEPTION 'migration 067 backfill failed: Credit Note count mismatch';
    END IF;
    IF EXISTS (
        SELECT 1
        FROM credit_notes AS note
        JOIN credit_note_backfill AS staged
          ON staged.claim_outcome_id = note.claim_outcome_id
        WHERE note.initial_amount_cents <> staged.initial_amount_cents
           OR note.remaining_amount_cents <> staged.initial_amount_cents
           OR note.source_invoice_id <> staged.source_invoice_id
           OR note.created_by_admin_user_id <> staged.created_by_admin_user_id
           OR note.created_at <> staged.created_at
           OR note.owner_user_id IS DISTINCT FROM staged.owner_user_id
           OR note.owner_company_id IS DISTINCT FROM staged.owner_company_id
    ) THEN
        RAISE EXCEPTION 'migration 067 backfill failed: reconstructed Credit Note mismatch';
    END IF;
END;
$$;

ALTER TABLE credit_notes
    ALTER COLUMN claim_outcome_id SET NOT NULL,
    ALTER COLUMN outcome_type SET NOT NULL,
    ALTER COLUMN source_invoice_id SET NOT NULL,
    ALTER COLUMN created_by_admin_user_id SET NOT NULL,
    DROP CONSTRAINT fk_credit_note_claim,
    DROP CONSTRAINT fk_credit_note_order,
    DROP CONSTRAINT fk_credit_note_invoice,
    DROP CONSTRAINT fk_credit_note_user,
    DROP COLUMN claim_id,
    DROP COLUMN order_id;

ALTER TABLE credit_notes
    ADD CONSTRAINT uq_credit_notes_claim_outcome UNIQUE (claim_outcome_id),
    ADD CONSTRAINT fk_credit_note_claim_outcome_type
        FOREIGN KEY (claim_outcome_id, outcome_type)
        REFERENCES claim_outcomes(id, outcome_type)
        ON DELETE RESTRICT,
    ADD CONSTRAINT chk_credit_note_outcome_type
        CHECK (outcome_type = 'CREDIT_NOTE'),
    ADD CONSTRAINT fk_credit_note_source_invoice
        FOREIGN KEY (source_invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_credit_note_owner_user
        FOREIGN KEY (owner_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_credit_note_owner_company
        FOREIGN KEY (owner_company_id)
        REFERENCES companies(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT chk_credit_note_exactly_one_owner
        CHECK (
            (owner_user_id IS NOT NULL AND owner_company_id IS NULL)
            OR (owner_user_id IS NULL AND owner_company_id IS NOT NULL)
        ),
    ADD CONSTRAINT fk_credit_note_created_by_admin
        FOREIGN KEY (created_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT;

CREATE INDEX idx_credit_notes_source_invoice_id
    ON credit_notes (source_invoice_id);

CREATE INDEX idx_credit_notes_owner_user_available
    ON credit_notes (owner_user_id, created_at, id)
    WHERE remaining_amount_cents > 0;

CREATE INDEX idx_credit_notes_owner_company_available
    ON credit_notes (owner_company_id, created_at, id)
    WHERE remaining_amount_cents > 0;

-- Verify the completed one-to-one materialization before the migration commits.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN credit_notes AS note ON note.claim_outcome_id = outcome.id
        WHERE outcome.outcome_type = 'CREDIT_NOTE'
        GROUP BY outcome.id
        HAVING COUNT(note.id) <> 1
    ) THEN
        RAISE EXCEPTION 'migration 067 final check failed: CREDIT_NOTE outcome realization mismatch';
    END IF;
    IF EXISTS (
        SELECT 1
        FROM credit_notes AS note
        JOIN claim_outcomes AS outcome ON outcome.id = note.claim_outcome_id
        WHERE outcome.outcome_type <> 'CREDIT_NOTE'
           OR note.outcome_type <> 'CREDIT_NOTE'
           OR note.initial_amount_cents <= 0
           OR note.remaining_amount_cents <> note.initial_amount_cents
           OR (note.owner_user_id IS NULL) = (note.owner_company_id IS NULL)
    ) THEN
        RAISE EXCEPTION 'migration 067 final check failed: invalid Credit Note';
    END IF;
    IF (SELECT COUNT(*) FROM credit_notes) <>
       (SELECT COUNT(*) FROM claim_outcomes WHERE outcome_type = 'CREDIT_NOTE') THEN
        RAISE EXCEPTION 'migration 067 final check failed: Credit Note count mismatch';
    END IF;
END;
$$;
