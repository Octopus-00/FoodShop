-- FoodShop migration 069: materialize granted REPLACEMENT outcomes.
-- Historical rows from the legacy replacements table cannot be reconstructed
-- safely. Existing REPLACEMENT outcomes are materialized as pending obligations;
-- no Stock mutation or delivery-date calculation occurs in this migration.

-- Reject every state that would require inventing an Outcome, Admin, timestamp,
-- Product, snapshot, address or quantity. This runs before destructive DDL.
DO $$
DECLARE
    problems TEXT[] := ARRAY[]::TEXT[];
BEGIN
    IF EXISTS (SELECT 1 FROM replacements) THEN
        problems := array_append(problems, 'legacy Replacement row exists');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              claim.id IS NULL
              OR claim.status <> 'ACCEPTED'
              OR claim.resolved_at IS NULL
              OR claim.resolved_by_admin_user_id IS NULL
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome belongs to an invalid Claim');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              outcome.created_by_admin_user_id <> claim.resolved_by_admin_user_id
              OR outcome.created_at <> claim.resolved_at
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome differs from Claim resolution');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              (SELECT COUNT(*)
               FROM claim_events AS event
               WHERE event.claim_id = claim.id
                 AND event.event_type = 'ACCEPTED') <> 1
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
        problems := array_append(problems, 'REPLACEMENT outcome has no coherent ACCEPTED event');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        LEFT JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN order_items AS item
          ON item.order_id = claim.order_id
         AND item.id = claim.order_item_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (customer_order.id IS NULL OR item.id IS NULL)
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has no coherent Order and OrderItem');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN order_items AS item
          ON item.order_id = claim.order_id
         AND item.id = claim.order_item_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              claim.claimed_quantity <= 0
              OR claim.claimed_quantity > item.quantity
              OR (
                  item.product_unit IN ('PIECE', 'BOUTEILLE', 'COLIS')
                  AND claim.claimed_quantity <> TRUNC(claim.claimed_quantity)
              )
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has an invalid quantity');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN order_items AS item
          ON item.order_id = claim.order_id
         AND item.id = claim.order_item_id
        LEFT JOIN products AS product ON product.id = item.product_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (item.product_id IS NULL OR product.id IS NULL)
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has no reconstructible Product');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN order_items AS item
          ON item.order_id = claim.order_id
         AND item.id = claim.order_item_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              item.product_reference IS NULL
              OR BTRIM(item.product_reference) = ''
              OR item.product_name IS NULL
              OR BTRIM(item.product_name) = ''
              OR item.product_unit IS NULL
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has incomplete Product snapshots');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN orders AS customer_order ON customer_order.id = claim.order_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (
              customer_order.delivery_address IS NULL
              OR BTRIM(customer_order.delivery_address) = ''
              OR customer_order.delivery_postal_code IS NULL
              OR BTRIM(customer_order.delivery_postal_code) = ''
              OR customer_order.delivery_locality IS NULL
              OR BTRIM(customer_order.delivery_locality) = ''
              OR customer_order.delivery_country IS NULL
              OR BTRIM(customer_order.delivery_country) = ''
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has incomplete delivery snapshots');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN users AS author ON author.id = outcome.created_by_admin_user_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND (author.id IS NULL OR author.role <> 'ADMIN')
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has an invalid Admin author');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN users AS owner ON owner.id = customer_order.customer_user_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND customer_order.company_id IS NULL
          AND (
              owner.id IS NULL
              OR owner.role <> 'USER'
              OR owner.customer_type <> 'INDIVIDUAL'
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has an invalid Individual owner');
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        JOIN claims AS claim ON claim.id = outcome.claim_id
        JOIN orders AS customer_order ON customer_order.id = claim.order_id
        LEFT JOIN companies AS company ON company.id = customer_order.company_id
        LEFT JOIN users AS owner ON owner.id = customer_order.customer_user_id
        WHERE outcome.outcome_type = 'REPLACEMENT'
          AND customer_order.company_id IS NOT NULL
          AND (
              company.id IS NULL
              OR company.main_account_user_id <> customer_order.customer_user_id
              OR owner.id IS NULL
              OR owner.role <> 'USER'
              OR owner.customer_type <> 'COMPANY'
          )
    ) THEN
        problems := array_append(problems, 'REPLACEMENT outcome has an invalid Company owner');
    END IF;

    IF cardinality(problems) > 0 THEN
        RAISE EXCEPTION 'migration 069 preflight failed: %', array_to_string(problems, '; ');
    END IF;
END;
$$;

CREATE TEMP TABLE replacement_backfill
ON COMMIT DROP
AS
SELECT
    outcome.id AS claim_outcome_id,
    item.product_id,
    item.product_reference,
    item.product_name,
    item.product_unit,
    claim.claimed_quantity AS quantity,
    customer_order.delivery_address,
    customer_order.delivery_postal_code,
    customer_order.delivery_locality,
    customer_order.delivery_country,
    outcome.created_by_admin_user_id,
    outcome.created_at
FROM claim_outcomes AS outcome
JOIN claims AS claim ON claim.id = outcome.claim_id
JOIN orders AS customer_order ON customer_order.id = claim.order_id
JOIN order_items AS item
  ON item.order_id = claim.order_id
 AND item.id = claim.order_item_id
WHERE outcome.outcome_type = 'REPLACEMENT';

CREATE TEMP TABLE replacement_stock_snapshot
ON COMMIT DROP
AS
SELECT id, product_id, quantity, updated_at
FROM stocks;

CREATE TEMP TABLE replacement_stock_movement_snapshot
ON COMMIT DROP
AS
SELECT id
FROM stock_movements;

CREATE TYPE replacement_status AS ENUM (
    'PENDING',
    'PREPARED',
    'DELIVERED'
);

CREATE TYPE replacement_event_type AS ENUM (
    'CREATED',
    'PREPARED',
    'DELIVERED'
);

-- No legacy row is allowed by the preflight. DROP without CASCADE deliberately
-- detects an unexpected dependency instead of silently removing it.
DROP TABLE replacements;

CREATE TABLE replacements (
    id BIGSERIAL PRIMARY KEY,

    claim_outcome_id BIGINT NOT NULL,
    outcome_type VARCHAR(30) NOT NULL,

    product_id BIGINT,
    product_reference VARCHAR(50) NOT NULL,
    product_name VARCHAR(255) NOT NULL,
    product_unit product_unit NOT NULL,
    quantity NUMERIC(12,3) NOT NULL,

    delivery_address VARCHAR(255) NOT NULL,
    delivery_postal_code VARCHAR(20) NOT NULL,
    delivery_locality VARCHAR(100) NOT NULL,
    delivery_country VARCHAR(100) NOT NULL,

    status replacement_status NOT NULL DEFAULT 'PENDING',
    planned_delivery_date DATE,

    created_by_admin_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    prepared_by_admin_user_id BIGINT,
    prepared_at TIMESTAMPTZ,
    delivered_by_admin_user_id BIGINT,
    delivered_at TIMESTAMPTZ,

    CONSTRAINT uq_replacements_claim_outcome
        UNIQUE (claim_outcome_id),
    CONSTRAINT fk_replacement_claim_outcome_type
        FOREIGN KEY (claim_outcome_id, outcome_type)
        REFERENCES claim_outcomes(id, outcome_type)
        ON DELETE RESTRICT,
    CONSTRAINT chk_replacement_outcome_type
        CHECK (outcome_type = 'REPLACEMENT'),
    CONSTRAINT fk_replacement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,
    CONSTRAINT fk_replacement_created_by_admin
        FOREIGN KEY (created_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_replacement_prepared_by_admin
        FOREIGN KEY (prepared_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_replacement_delivered_by_admin
        FOREIGN KEY (delivered_by_admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_replacement_quantity
        CHECK (quantity > 0),
    CONSTRAINT chk_replacement_quantity_unit
        CHECK (
            product_unit NOT IN ('PIECE', 'BOUTEILLE', 'COLIS')
            OR quantity = TRUNC(quantity)
        ),
    CONSTRAINT chk_replacement_active_product
        CHECK (status = 'DELIVERED' OR product_id IS NOT NULL),
    CONSTRAINT chk_replacement_status_lifecycle
        CHECK (
            (
                status = 'PENDING'
                AND planned_delivery_date IS NULL
                AND prepared_by_admin_user_id IS NULL
                AND prepared_at IS NULL
                AND delivered_by_admin_user_id IS NULL
                AND delivered_at IS NULL
            )
            OR
            (
                status = 'PREPARED'
                AND planned_delivery_date IS NOT NULL
                AND prepared_by_admin_user_id IS NOT NULL
                AND prepared_at IS NOT NULL
                AND delivered_by_admin_user_id IS NULL
                AND delivered_at IS NULL
            )
            OR
            (
                status = 'DELIVERED'
                AND planned_delivery_date IS NOT NULL
                AND prepared_by_admin_user_id IS NOT NULL
                AND prepared_at IS NOT NULL
                AND delivered_by_admin_user_id IS NOT NULL
                AND delivered_at IS NOT NULL
            )
        ),
    CONSTRAINT chk_replacement_timestamp_order
        CHECK (
            created_at <= updated_at
            AND (prepared_at IS NULL OR created_at <= prepared_at)
            AND (
                delivered_at IS NULL
                OR (prepared_at IS NOT NULL AND prepared_at <= delivered_at)
            )
        )
);

CREATE TABLE replacement_events (
    id BIGSERIAL PRIMARY KEY,
    replacement_id BIGINT NOT NULL,
    event_type replacement_event_type NOT NULL,
    admin_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_replacement_event_replacement
        FOREIGN KEY (replacement_id)
        REFERENCES replacements(id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_replacement_event_admin
        FOREIGN KEY (admin_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    CONSTRAINT uq_replacement_event_type
        UNIQUE (replacement_id, event_type)
);

CREATE TABLE active_replacement_products (
    replacement_id BIGINT PRIMARY KEY,
    product_id BIGINT NOT NULL,

    CONSTRAINT fk_active_replacement_product_replacement
        FOREIGN KEY (replacement_id)
        REFERENCES replacements(id)
        ON DELETE CASCADE,
    CONSTRAINT fk_active_replacement_product_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE RESTRICT
);

CREATE FUNCTION lock_and_validate_active_replacement_product_guard()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM 1 FROM replacements WHERE id = NEW.replacement_id FOR UPDATE;
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM 1 FROM replacements WHERE id = OLD.replacement_id FOR UPDATE;
    ELSE
        PERFORM 1
        FROM replacements
        WHERE id IN (OLD.replacement_id, NEW.replacement_id)
        ORDER BY id
        FOR UPDATE;
    END IF;

    IF TG_OP <> 'DELETE' AND NOT EXISTS (
        SELECT 1
        FROM replacements AS replacement
        WHERE replacement.id = NEW.replacement_id
          AND replacement.status IN ('PENDING', 'PREPARED')
          AND replacement.product_id = NEW.product_id
    ) THEN
        RAISE EXCEPTION 'active Replacement Product guard requires a matching active Replacement'
            USING ERRCODE = 'check_violation';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_lock_and_validate_active_replacement_product_guard
    BEFORE INSERT OR UPDATE OR DELETE ON active_replacement_products
    FOR EACH ROW
    EXECUTE FUNCTION lock_and_validate_active_replacement_product_guard();

CREATE FUNCTION sync_active_replacement_product_from_replacement()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE'
       OR (
           TG_OP = 'UPDATE'
           AND (
               NEW.status = 'DELIVERED'
               OR NEW.product_id IS DISTINCT FROM OLD.product_id
           )
       ) THEN
        DELETE FROM active_replacement_products
        WHERE replacement_id = OLD.id;
    END IF;

    IF TG_OP IN ('INSERT', 'UPDATE')
       AND NEW.status IN ('PENDING', 'PREPARED') THEN
        INSERT INTO active_replacement_products (replacement_id, product_id)
        VALUES (NEW.id, NEW.product_id)
        ON CONFLICT (replacement_id) DO NOTHING;
    END IF;

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_sync_active_replacement_product_from_replacement
    AFTER INSERT OR UPDATE OF status, product_id OR DELETE ON replacements
    FOR EACH ROW
    EXECUTE FUNCTION sync_active_replacement_product_from_replacement();

CREATE FUNCTION restore_required_active_replacement_product_guard()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO active_replacement_products (replacement_id, product_id)
    SELECT replacement.id, replacement.product_id
    FROM replacements AS replacement
    WHERE replacement.id = OLD.replacement_id
      AND replacement.status IN ('PENDING', 'PREPARED')
      AND replacement.product_id = OLD.product_id
    ON CONFLICT (replacement_id) DO NOTHING;

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_restore_required_active_replacement_product_guard
    AFTER DELETE OR UPDATE ON active_replacement_products
    FOR EACH ROW
    EXECUTE FUNCTION restore_required_active_replacement_product_guard();

CREATE INDEX idx_replacements_status_created_id
    ON replacements (status, created_at, id);

CREATE INDEX idx_replacements_product_id
    ON replacements (product_id);

CREATE INDEX idx_replacement_events_replacement_created_id
    ON replacement_events (replacement_id, created_at, id);

CREATE INDEX idx_active_replacement_products_product_id
    ON active_replacement_products (product_id);

INSERT INTO replacements (
    claim_outcome_id,
    outcome_type,
    product_id,
    product_reference,
    product_name,
    product_unit,
    quantity,
    delivery_address,
    delivery_postal_code,
    delivery_locality,
    delivery_country,
    status,
    created_by_admin_user_id,
    created_at,
    updated_at
)
SELECT
    claim_outcome_id,
    'REPLACEMENT',
    product_id,
    product_reference,
    product_name,
    product_unit,
    quantity,
    delivery_address,
    delivery_postal_code,
    delivery_locality,
    delivery_country,
    'PENDING',
    created_by_admin_user_id,
    created_at,
    created_at
FROM replacement_backfill
ORDER BY created_at, claim_outcome_id;

INSERT INTO replacement_events (
    replacement_id,
    event_type,
    admin_user_id,
    created_at
)
SELECT id, 'CREATED', created_by_admin_user_id, created_at
FROM replacements
ORDER BY created_at, id;

-- The new enum label must not be used as an enum value before this transaction
-- commits. Later constraints compare its textual representation instead.
ALTER TYPE stock_movement_type ADD VALUE 'REPLACEMENT';

ALTER TABLE stock_movements
    ADD COLUMN replacement_id BIGINT,
    ADD CONSTRAINT fk_stock_movement_replacement
        FOREIGN KEY (replacement_id)
        REFERENCES replacements(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT chk_stock_movement_replacement_source
        CHECK (
            (
                movement_type::TEXT = 'REPLACEMENT'
                AND replacement_id IS NOT NULL
                AND order_item_id IS NULL
            )
            OR
            (
                movement_type::TEXT <> 'REPLACEMENT'
                AND replacement_id IS NULL
            )
        );

CREATE UNIQUE INDEX uq_stock_movements_replacement_id
    ON stock_movements (replacement_id)
    WHERE replacement_id IS NOT NULL;

-- Verify the completed one-to-one materialization and prove that the backfill
-- performed no Stock operation before committing the migration.
DO $$
BEGIN
    IF (SELECT COUNT(*) FROM replacements) <>
       (SELECT COUNT(*) FROM claim_outcomes WHERE outcome_type = 'REPLACEMENT') THEN
        RAISE EXCEPTION 'migration 069 final check failed: Replacement count mismatch';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM claim_outcomes AS outcome
        LEFT JOIN replacements AS replacement
          ON replacement.claim_outcome_id = outcome.id
        WHERE outcome.outcome_type = 'REPLACEMENT'
        GROUP BY outcome.id
        HAVING COUNT(replacement.id) <> 1
    ) THEN
        RAISE EXCEPTION 'migration 069 final check failed: REPLACEMENT outcome realization mismatch';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM replacements AS replacement
        JOIN claim_outcomes AS outcome ON outcome.id = replacement.claim_outcome_id
        WHERE outcome.outcome_type <> 'REPLACEMENT'
           OR replacement.outcome_type <> 'REPLACEMENT'
           OR replacement.status <> 'PENDING'
           OR replacement.planned_delivery_date IS NOT NULL
           OR replacement.prepared_by_admin_user_id IS NOT NULL
           OR replacement.prepared_at IS NOT NULL
           OR replacement.delivered_by_admin_user_id IS NOT NULL
           OR replacement.delivered_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'migration 069 final check failed: invalid backfilled Replacement';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM replacements AS replacement
        LEFT JOIN replacement_events AS event
          ON event.replacement_id = replacement.id
         AND event.event_type = 'CREATED'
        GROUP BY replacement.id, replacement.created_by_admin_user_id, replacement.created_at
        HAVING COUNT(event.id) <> 1
            OR BOOL_OR(event.admin_user_id <> replacement.created_by_admin_user_id)
            OR BOOL_OR(event.created_at <> replacement.created_at)
    ) THEN
        RAISE EXCEPTION 'migration 069 final check failed: Replacement CREATED event mismatch';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM replacements AS replacement
        LEFT JOIN active_replacement_products AS guard
          ON guard.replacement_id = replacement.id
        WHERE replacement.status IN ('PENDING', 'PREPARED')
        GROUP BY replacement.id, replacement.product_id
        HAVING COUNT(guard.replacement_id) <> 1
            OR BOOL_OR(guard.product_id <> replacement.product_id)
    ) OR EXISTS (
        SELECT 1
        FROM active_replacement_products AS guard
        LEFT JOIN replacements AS replacement ON replacement.id = guard.replacement_id
        WHERE replacement.id IS NULL
           OR replacement.status = 'DELIVERED'
           OR guard.product_id <> replacement.product_id
    ) THEN
        RAISE EXCEPTION 'migration 069 final check failed: active Product guard mismatch';
    END IF;

    IF EXISTS (SELECT 1 FROM stock_movements WHERE replacement_id IS NOT NULL) THEN
        RAISE EXCEPTION 'migration 069 final check failed: unexpected Replacement Stock movement';
    END IF;

    IF EXISTS (
        SELECT id, product_id, quantity, updated_at FROM stocks
        EXCEPT
        SELECT id, product_id, quantity, updated_at FROM replacement_stock_snapshot
    ) OR EXISTS (
        SELECT id, product_id, quantity, updated_at FROM replacement_stock_snapshot
        EXCEPT
        SELECT id, product_id, quantity, updated_at FROM stocks
    ) THEN
        RAISE EXCEPTION 'migration 069 final check failed: Stock changed during backfill';
    END IF;

    IF (SELECT COUNT(*) FROM stock_movements) <>
       (SELECT COUNT(*) FROM replacement_stock_movement_snapshot) THEN
        RAISE EXCEPTION 'migration 069 final check failed: Stock movement count changed';
    END IF;
END;
$$;
