-- Migration 038 : remplace le taux de TVA copié dans products par une référence
-- vers tax_categories, qui devient l'unique source de vérité pour le taux courant.
-- Conserver simultanément tva_rate et tax_category_id permettrait aux deux valeurs
-- de diverger. Le taux historique des ventes sera traité séparément en migration 040.

-- La colonne reste temporairement nullable pendant le contrôle et le backfill des
-- anciennes lignes. Elle deviendra obligatoire une fois chaque produit associé.
ALTER TABLE products
    ADD COLUMN tax_category_id BIGINT;

-- Avant toute association, ces deux gardes refusent les données impossibles à
-- migrer sans décision métier : un taux absent ou un taux présent plusieurs fois.
-- Aucune catégorie fiscale n'est créée et aucune correspondance n'est choisie
-- arbitrairement. Le Runner annulera toute la transaction si une garde échoue.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM products AS p
        WHERE NOT EXISTS (
            SELECT 1
            FROM tax_categories AS tc
            WHERE tc.rate = p.tva_rate
        )
    ) THEN
        RAISE EXCEPTION 'migration 038: product tax rate has no matching tax category';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM products AS p
        JOIN tax_categories AS tc ON tc.rate = p.tva_rate
        GROUP BY p.tva_rate
        HAVING COUNT(DISTINCT tc.id) > 1
    ) THEN
        RAISE EXCEPTION 'migration 038: product tax rate matches multiple tax categories';
    END IF;
END
$$;

-- Les gardes précédentes garantissent ici une correspondance exacte et unique.
-- L'état active n'intervient volontairement pas : une catégorie fiscale devenue
-- inactive peut rester liée à un produit existant. La sélection future d'une
-- catégorie inactive relèvera de la logique du Service Products.
UPDATE products AS p
SET tax_category_id = tc.id
FROM tax_categories AS tc
WHERE tc.rate = p.tva_rate;

-- Cette dernière garde vérifie directement le résultat du backfill avant que la
-- colonne devienne NOT NULL. Elle protège aussi contre une évolution inattendue
-- des données ou de la requête de correspondance.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM products
        WHERE tax_category_id IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 038: product remains without a tax category';
    END IF;
END
$$;

ALTER TABLE products
    ALTER COLUMN tax_category_id SET NOT NULL;

-- NO ACTION est la politique explicite de mise à jour de la clé référencée.
-- RESTRICT empêche la suppression d'une catégorie encore utilisée par un produit.
ALTER TABLE products
    ADD CONSTRAINT fk_product_tax_category
    FOREIGN KEY (tax_category_id)
    REFERENCES tax_categories (id)
    ON UPDATE NO ACTION
    ON DELETE RESTRICT;

-- Cet index accélère les recherches et jointures de produits par catégorie fiscale.
CREATE INDEX idx_products_tax_category_id
    ON products (tax_category_id);

-- La contrainte dépend de l'ancienne colonne : elle est retirée explicitement
-- avant la colonne pour rendre l'intention lisible. Le taux courant se lit désormais
-- via tax_categories ; products ne conserve donc aucune seconde source de vérité.
ALTER TABLE products
    DROP CONSTRAINT chk_product_tva,
    DROP COLUMN tva_rate;
