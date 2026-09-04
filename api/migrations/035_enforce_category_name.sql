-- Migration 035 : garantit les règles V1 du nom des catégories et indexe
-- les clés étrangères utilisées lors des recherches et suppressions.
-- Les données existantes ne sont pas corrigées : une valeur incompatible fait
-- échouer la migration, que le Migration Runner exécute dans une transaction.

-- BTRIM sans second argument retire l'espace ASCII U+0020 aux extrémités.
-- Le CHECK exige donc un nom déjà normalisé et interdit la chaîne vide.
ALTER TABLE categories
    ADD CONSTRAINT chk_category_name_normalized
    CHECK (
        name = BTRIM(name)
        AND name <> ''
    );

-- LOWER rend l'unicité insensible à la casse. Le CHECK précédent garantit que
-- le nom stocké est déjà normalisé, donc BTRIM n'est pas répété dans l'index.
CREATE UNIQUE INDEX categories_name_ci_uidx
    ON categories (LOWER(name));

-- PostgreSQL ne crée pas automatiquement d'index sur le côté enfant d'une FK.
-- Celui-ci accélère la recherche des sous-catégories d'une catégorie et le
-- contrôle de ON DELETE RESTRICT lors d'une suppression de catégorie.
CREATE INDEX idx_subcategories_category_id
    ON subcategories (category_id);

-- Même principe pour les produits qui référencent directement une catégorie.
CREATE INDEX idx_products_category_id
    ON products (category_id);
