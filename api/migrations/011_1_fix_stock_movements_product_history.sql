-- Lecture pédagogique — conserver un mouvement après suppression de son produit.
-- Dépend de 011_stock_movements.sql et de products créée par 008_products.sql.
-- Le tri numérique de api/internal/migrations/runner.go place 011 avant cette sous-version 011_1.
-- ALTER TABLE modifie une table existante ; chaque point-virgule termine une opération.
-- DROP CONSTRAINT retire l’ancienne clé étrangère avant de la remplacer.
-- ALTER COLUMN ... DROP NOT NULL rend product_id facultatif, condition nécessaire à SET NULL.
-- ADD COLUMN ajoute deux textes historiques VARCHAR(n), limités à n caractères.
-- Ces colonnes sont initialement NULL : aucun UPDATE ne copie les produits existants ici.
-- ADD CONSTRAINT recrée la FOREIGN KEY ; REFERENCES vérifie products(id).
-- ON DELETE SET NULL conserve le mouvement en effaçant son lien si le produit est supprimé.
-- La conservation du nom et de la référence exige leur renseignement par le code métier.

ALTER TABLE stock_movements
    DROP CONSTRAINT fk_stock_movement_product;

ALTER TABLE stock_movements
    ALTER COLUMN product_id DROP NOT NULL;

ALTER TABLE stock_movements
    ADD COLUMN product_reference VARCHAR(50);

ALTER TABLE stock_movements
    ADD COLUMN product_name VARCHAR(255);

ALTER TABLE stock_movements
    ADD CONSTRAINT fk_stock_movement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL;

