-- Fait évoluer l'ancien vocabulaire "crate" vers l'unique domaine Packaging.
-- Les quatre types existants conservent leur identité et leurs timestamps.
-- La valeur unitaire reste strictement informative : aucune règle de cette
-- migration ne modifie les totaux Order, Invoice, TVA ou paiement.

-- Une ligne crate_movements ne peut pas être rattachée automatiquement à une
-- Company avec certitude. La migration refuse donc de fabriquer cette relation.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM crate_movements) THEN
        RAISE EXCEPTION 'migration 060: existing crate movements require manual resolution';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM crate_types
        GROUP BY LOWER(name)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'migration 060: case-insensitive packaging type name collision';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM crate_types
        WHERE name = '' OR name <> BTRIM(name)
    ) THEN
        RAISE EXCEPTION 'migration 060: invalid packaging type name';
    END IF;
END;
$$;

-- sort_order fournit un ordre d'affichage explicite et indépendant des IDs.
-- Seule cette nouvelle colonne est backfillée : les données historiques des
-- types ne sont ni recréées ni réécrites.
ALTER TABLE crate_types
    ADD COLUMN sort_order INTEGER;

UPDATE crate_types
SET sort_order = CASE name
    WHEN 'IFCO LL' THEN 1
    WHEN 'G1' THEN 2
    WHEN 'Palette' THEN 3
    WHEN 'Palox' THEN 4
END;

-- Cette branche préserve aussi un éventuel type supplémentaire : il est placé
-- après les quatre types initiaux, dans l'ordre stable de son ID.
WITH additional_types AS (
    SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS position
    FROM crate_types
    WHERE sort_order IS NULL
)
UPDATE crate_types AS types
SET sort_order = 4 + additional_types.position
FROM additional_types
WHERE types.id = additional_types.id;

-- Le renommage conserve les lignes et l'OID PostgreSQL de la table. Renommer
-- aussi la séquence et les contraintes évite une dette durable crate_*.
ALTER TABLE crate_types
    DROP CONSTRAINT crate_types_name_key;

ALTER TABLE crate_types RENAME TO packaging_types;
ALTER SEQUENCE crate_types_id_seq RENAME TO packaging_types_id_seq;

ALTER TABLE packaging_types
    RENAME CONSTRAINT crate_types_pkey TO packaging_types_pkey;
ALTER TABLE packaging_types
    RENAME CONSTRAINT chk_crate_type_value TO chk_packaging_type_value;

ALTER TABLE packaging_types
    ALTER COLUMN sort_order SET NOT NULL,
    ADD CONSTRAINT chk_packaging_type_name
        CHECK (name <> '' AND name = BTRIM(name)),
    ADD CONSTRAINT chk_packaging_type_sort_order
        CHECK (sort_order > 0),
    ADD CONSTRAINT uq_packaging_types_sort_order
        UNIQUE (sort_order);

-- LOWER(name) rend Palette, PALETTE et palette équivalents pour l'unicité.
CREATE UNIQUE INDEX uq_packaging_types_name_lower
    ON packaging_types (LOWER(name));

-- Le nouvel enum exprime directement le signe du ledger. OPENING_BALANCE
-- distingue un état initial réel d'une livraison historique inventée.
CREATE TYPE packaging_movement_type AS ENUM (
    'DELIVERY',
    'RETURN',
    'ADJUSTMENT',
    'OPENING_BALANCE'
);

-- La table historique est vide grâce à la garde ci-dessus. Elle peut donc être
-- transformée sans perdre de mouvement ni deviner une Company propriétaire.
ALTER TABLE crate_movements
    DROP CONSTRAINT fk_crate_movement_customer,
    DROP CONSTRAINT fk_crate_movement_order,
    DROP CONSTRAINT fk_crate_movement_type,
    DROP CONSTRAINT fk_crate_movement_user,
    DROP CONSTRAINT chk_crate_movement_quantity;

ALTER TABLE crate_movements RENAME TO packaging_movements;
ALTER SEQUENCE crate_movements_id_seq RENAME TO packaging_movements_id_seq;

ALTER TABLE packaging_movements
    RENAME CONSTRAINT crate_movements_pkey TO packaging_movements_pkey;

ALTER TABLE packaging_movements
    RENAME COLUMN customer_user_id TO company_id;
ALTER TABLE packaging_movements
    RENAME COLUMN crate_type_id TO packaging_type_id;
ALTER TABLE packaging_movements
    RENAME COLUMN quantity TO quantity_delta;

ALTER TABLE packaging_movements
    ALTER COLUMN movement_type TYPE packaging_movement_type
        USING (
            CASE movement_type::TEXT
                WHEN 'DELIVERED' THEN 'DELIVERY'
                WHEN 'RECEIVED' THEN 'RETURN'
                WHEN 'ADJUSTMENT' THEN 'ADJUSTMENT'
            END
        )::packaging_movement_type,
    ALTER COLUMN quantity_delta TYPE BIGINT USING quantity_delta::BIGINT,
    ALTER COLUMN created_by_user_id SET NOT NULL,
    ADD COLUMN occurred_at TIMESTAMPTZ NOT NULL;

DROP TYPE crate_movement_type;

ALTER TABLE packaging_movements
    ADD CONSTRAINT fk_packaging_movement_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_packaging_movement_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_packaging_movement_type
        FOREIGN KEY (packaging_type_id)
        REFERENCES packaging_types(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_packaging_movement_created_by
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT chk_packaging_movement_sign
        CHECK (
            (movement_type = 'DELIVERY' AND quantity_delta > 0)
            OR (movement_type = 'RETURN' AND quantity_delta < 0)
            OR (movement_type IN ('ADJUSTMENT', 'OPENING_BALANCE') AND quantity_delta <> 0)
        ),
    ADD CONSTRAINT chk_packaging_movement_reason
        CHECK (
            (
                movement_type IN ('ADJUSTMENT', 'OPENING_BALANCE')
                AND reason IS NOT NULL
                AND reason <> ''
                AND reason = BTRIM(reason)
            )
            OR (
                movement_type IN ('DELIVERY', 'RETURN')
                AND (reason IS NULL OR (reason <> '' AND reason = BTRIM(reason)))
            )
        );

-- Ces index servent respectivement l'historique Company, le calcul du solde
-- d'un type et la recherche des mouvements issus d'une Order.
CREATE INDEX idx_packaging_movements_company_occurred
    ON packaging_movements (company_id, occurred_at DESC, id DESC);

CREATE INDEX idx_packaging_movements_company_type_occurred
    ON packaging_movements (company_id, packaging_type_id, occurred_at DESC, id DESC);

CREATE INDEX idx_packaging_movements_order
    ON packaging_movements (order_id)
    WHERE order_id IS NOT NULL;

-- Une livraison autoritaire ne peut produire qu'un DELIVERY et un RETURN par
-- type et Order. Les mouvements sans Order et les ajustements restent multiples.
CREATE UNIQUE INDEX uq_packaging_movements_order_type_kind
    ON packaging_movements (order_id, packaging_type_id, movement_type)
    WHERE order_id IS NOT NULL
      AND movement_type IN ('DELIVERY', 'RETURN');

-- Les snapshots Packaging appartiennent au document Invoice. Les libellés,
-- valeurs et ordre sont copiés afin qu'une facture historique ne dépende jamais
-- de la configuration Packaging courante. Les quantités 0/0 sont autorisées.
CREATE TABLE invoice_packaging_lines (
    id BIGSERIAL PRIMARY KEY,

    invoice_id BIGINT NOT NULL,
    packaging_type_id BIGINT NOT NULL,

    name_snapshot VARCHAR(100) NOT NULL,
    unit_value_cents_snapshot INTEGER NOT NULL,
    sort_order_snapshot INTEGER NOT NULL,

    delivered_quantity BIGINT NOT NULL,
    returned_quantity BIGINT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_invoice_packaging_line_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_invoice_packaging_line_type
        FOREIGN KEY (packaging_type_id)
        REFERENCES packaging_types(id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_invoice_packaging_line_name
        CHECK (name_snapshot <> '' AND name_snapshot = BTRIM(name_snapshot)),
    CONSTRAINT chk_invoice_packaging_line_value
        CHECK (unit_value_cents_snapshot >= 0),
    CONSTRAINT chk_invoice_packaging_line_sort_order
        CHECK (sort_order_snapshot > 0),
    CONSTRAINT chk_invoice_packaging_line_delivered
        CHECK (delivered_quantity >= 0),
    CONSTRAINT chk_invoice_packaging_line_returned
        CHECK (returned_quantity >= 0),
    CONSTRAINT uq_invoice_packaging_line_type
        UNIQUE (invoice_id, packaging_type_id)
);

