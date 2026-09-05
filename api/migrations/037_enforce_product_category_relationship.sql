-- Migration 037 : garantit qu'un produit référence une sous-catégorie qui
-- appartient réellement à la catégorie stockée sur ce même produit.
-- Le Migration Runner exécute ce fichier dans une transaction : aucune donnée
-- incompatible n'est corrigée automatiquement et tout échec annule l'ensemble.

-- Une FOREIGN KEY composite doit cibler une clé primaire, une contrainte UNIQUE
-- ou un index unique portant sur les mêmes colonnes. La clé primaire existante
-- couvre seulement id ; cette clé candidate rend (category_id, id) référençable.
-- L'index simple idx_subcategories_category_id reste volontairement conservé.
ALTER TABLE subcategories
    ADD CONSTRAINT uq_subcategories_category_id_id
    UNIQUE (category_id, id);

-- Les deux anciennes clés étrangères vérifiaient séparément l'existence de la
-- catégorie et de la sous-catégorie, sans vérifier leur relation. Elles sont
-- retirées ensemble avant l'ajout de la garantie composite ci-dessous.
ALTER TABLE products
    DROP CONSTRAINT fk_product_category,
    DROP CONSTRAINT fk_product_subcategory;

-- L'ordre des colonnes locales correspond exactement à celui de la clé
-- candidate référencée. RESTRICT refuse la modification ou la suppression du
-- couple parent tant qu'un produit l'utilise. La FK fk_subcategory_category,
-- conservée sur subcategories, continue de garantir l'existence de la catégorie.
ALTER TABLE products
    ADD CONSTRAINT fk_product_category_subcategory
    FOREIGN KEY (category_id, subcategory_id)
    REFERENCES subcategories (category_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT;
