-- Lecture pédagogique — Quantité courante disponible pour chaque produit.
-- Dépendances : 008_products.sql (products).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- UNIQUE(product_id) autorise au plus une ligne de stock par produit, sans en créer automatiquement une.

CREATE TABLE stocks (
    id BIGSERIAL PRIMARY KEY,

    product_id BIGINT NOT NULL UNIQUE,

    quantity NUMERIC(12,3) NOT NULL DEFAULT 0,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien product_id -> products.id ; le parent vient de 008_products.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_stock_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_stock_quantity
        CHECK (quantity >= 0)
);

