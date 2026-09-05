-- Migration 040 : complète les photographies historiques des produits.
-- Un snapshot doit rester lisible même si le produit courant change ou disparaît ;
-- une ancienne commande ou facture ne doit donc jamais être recalculée depuis products.

-- product_id reste nullable : les clés étrangères existantes utilisent ON DELETE
-- SET NULL afin de préserver les lignes historiques après suppression du produit.
-- Seules les informations historiquement absentes sont ajoutées ici.
ALTER TABLE order_items
    ADD COLUMN product_origin VARCHAR(100),
    ADD COLUMN product_unit product_unit,
    ADD COLUMN vat_rate NUMERIC(5,2);

ALTER TABLE invoice_items
    ADD COLUMN product_unit product_unit;

-- Les snapshots déjà présents ne sont jamais remplacés. Une référence NULL peut
-- être reconstruite tant que product_id désigne encore le produit ; les nouvelles
-- colonnes sont remplies depuis le produit et sa catégorie fiscale courants.
UPDATE order_items AS oi
SET product_reference = CASE
        WHEN oi.product_reference IS NULL THEN p.reference
        ELSE oi.product_reference
    END,
    product_origin = p.origin,
    product_unit = p.unit,
    vat_rate = tc.rate
FROM products AS p
JOIN tax_categories AS tc ON tc.id = p.tax_category_id
WHERE oi.product_id = p.id;

UPDATE invoice_items AS ii
SET product_reference = CASE
        WHEN ii.product_reference IS NULL THEN p.reference
        ELSE ii.product_reference
    END,
    product_unit = p.unit
FROM products AS p
WHERE ii.product_id = p.id;

-- Les mouvements de stock ont seulement besoin d'une référence et d'un nom pour
-- rester identifiables. Chaque champ déjà renseigné conserve sa valeur historique.
UPDATE stock_movements AS sm
SET product_reference = CASE
        WHEN sm.product_reference IS NULL THEN p.reference
        ELSE sm.product_reference
    END,
    product_name = CASE
        WHEN sm.product_name IS NULL THEN p.name
        ELSE sm.product_name
    END
FROM products AS p
WHERE sm.product_id = p.id;

-- Une ligne déjà orpheline et privée d'un snapshot obligatoire ne peut plus être
-- reconstruite honnêtement. La migration échoue alors au lieu d'inventer une valeur.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM order_items
        WHERE product_reference IS NULL
           OR product_unit IS NULL
           OR vat_rate IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 040: order item history cannot be reconstructed';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM invoice_items
        WHERE product_reference IS NULL
           OR product_unit IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 040: invoice item history cannot be reconstructed';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM stock_movements
        WHERE product_reference IS NULL
           OR product_name IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 040: stock movement history cannot be reconstructed';
    END IF;
END
$$;

ALTER TABLE order_items
    ALTER COLUMN product_reference SET NOT NULL,
    ALTER COLUMN product_unit SET NOT NULL,
    ALTER COLUMN vat_rate SET NOT NULL,
    ADD CONSTRAINT chk_order_item_vat_rate
        CHECK (vat_rate >= 0);

ALTER TABLE invoice_items
    ALTER COLUMN product_reference SET NOT NULL,
    ALTER COLUMN product_unit SET NOT NULL;

ALTER TABLE stock_movements
    ALTER COLUMN product_reference SET NOT NULL,
    ALTER COLUMN product_name SET NOT NULL;

-- PostgreSQL n'indexe pas automatiquement le côté enfant d'une clé étrangère.
-- Ces index accélèrent la recherche des historiques liés et le traitement de
-- ON DELETE SET NULL lorsque le produit parent est supprimé.
CREATE INDEX idx_order_items_product_id
    ON order_items (product_id);

CREATE INDEX idx_invoice_items_product_id
    ON invoice_items (product_id);

CREATE INDEX idx_stock_movements_product_id
    ON stock_movements (product_id);

-- replacements conserve volontairement son modèle actuel : ses snapshots ne sont
-- pas étendus dans cette migration.
