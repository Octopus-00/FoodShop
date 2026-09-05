-- Migration 036 : garantit les règles V1 du nom des sous-catégories et
-- complète l'indexation de la relation entre produits et sous-catégories.
-- Les données existantes ne sont pas corrigées : une valeur incompatible fait
-- échouer la migration, que le Migration Runner exécute dans une transaction.

-- BTRIM sans second argument retire l'espace ASCII U+0020 aux extrémités.
-- Le CHECK exige donc un nom déjà normalisé et interdit la chaîne vide.
ALTER TABLE subcategories
    ADD CONSTRAINT chk_subcategory_name_normalized
    CHECK (
        name = BTRIM(name)
        AND name <> ''
    );

-- L'unicité associe le parent au nom insensible à la casse : un même parent
-- ne peut pas contenir Frais et FRAIS, mais deux catégories différentes peuvent
-- chacune posséder une sous-catégorie nommée Frais.
CREATE UNIQUE INDEX subcategories_category_name_ci_uidx
    ON subcategories (category_id, LOWER(name));

-- PostgreSQL ne crée pas automatiquement d'index sur le côté enfant d'une FK.
-- Cet index accélère la recherche des produits d'une sous-catégorie et le
-- contrôle de ON DELETE RESTRICT lors de sa suppression.
CREATE INDEX idx_products_subcategory_id
    ON products (subcategory_id);
