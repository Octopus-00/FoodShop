-- Ajoute des colonnes structurées aux événements d'édition de ligne.
-- Toutes sont nullables afin que les événements historiques déjà présents
-- restent valides sans backfill artificiel.
ALTER TABLE order_events
    ADD COLUMN order_item_id BIGINT,
    ADD COLUMN product_id BIGINT,
    ADD COLUMN product_reference VARCHAR(50),
    ADD COLUMN product_name VARCHAR(255),
    ADD COLUMN quantity_before NUMERIC(12,3),
    ADD COLUMN quantity_after NUMERIC(12,3);

-- order_item_id et product_id sont volontairement des identifiants snapshots,
-- sans FOREIGN KEY. Une FK restrictive empêcherait le retrait d'une ligne ou
-- d'un produit ; ON DELETE SET NULL effacerait l'identité que l'historique doit
-- conserver. La commande parente reste liée par la FK existante.
--
-- Le CHECK décrit les quatre formes autorisées : ajout, modification, retrait,
-- ou événement historique sans donnée de ligne. btrim refuse les snapshots
-- vides et NUMERIC(12,3) conserve les quantités sans float.
ALTER TABLE order_events
    ADD CONSTRAINT chk_order_event_item_change
    CHECK (
        (
            event_type = 'ITEM_ADDED'
            AND order_item_id IS NOT NULL AND order_item_id > 0
            AND product_id IS NOT NULL AND product_id > 0
            AND product_reference IS NOT NULL AND btrim(product_reference) <> ''
            AND product_name IS NOT NULL AND btrim(product_name) <> ''
            AND quantity_before IS NULL
            AND quantity_after IS NOT NULL AND quantity_after > 0
        )
        OR (
            event_type = 'ITEM_UPDATED'
            AND order_item_id IS NOT NULL AND order_item_id > 0
            AND product_id IS NOT NULL AND product_id > 0
            AND product_reference IS NOT NULL AND btrim(product_reference) <> ''
            AND product_name IS NOT NULL AND btrim(product_name) <> ''
            AND quantity_before IS NOT NULL AND quantity_before > 0
            AND quantity_after IS NOT NULL AND quantity_after > 0
            AND quantity_before <> quantity_after
        )
        OR (
            event_type = 'ITEM_REMOVED'
            AND order_item_id IS NOT NULL AND order_item_id > 0
            AND product_id IS NOT NULL AND product_id > 0
            AND product_reference IS NOT NULL AND btrim(product_reference) <> ''
            AND product_name IS NOT NULL AND btrim(product_name) <> ''
            AND quantity_before IS NOT NULL AND quantity_before > 0
            AND quantity_after IS NULL
        )
        OR (
            event_type NOT IN ('ITEM_ADDED', 'ITEM_UPDATED', 'ITEM_REMOVED')
            AND order_item_id IS NULL
            AND product_id IS NULL
            AND product_reference IS NULL
            AND product_name IS NULL
            AND quantity_before IS NULL
            AND quantity_after IS NULL
        )
    );
