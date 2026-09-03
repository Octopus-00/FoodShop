-- Lecture pédagogique — Produits fournis en remplacement à la suite d’une réclamation.
-- Dépendances : 024_claims.sql (claims); 012_orders.sql (orders); 013_order_items.sql (order_items); 008_products.sql (products); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- DATE conserve une date sans heure ; CURRENT_DATE désigne la date courante de la transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les champs product_reference et product_name conservent une description indépendante du produit.

CREATE TABLE replacements (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    order_id BIGINT NOT NULL,

    order_item_id BIGINT NOT NULL,

    product_id BIGINT,

    product_reference VARCHAR(50),

    product_name VARCHAR(255) NOT NULL,

    claimed_quantity NUMERIC(12,3) NOT NULL,

    replacement_quantity NUMERIC(12,3) NOT NULL,

    replacement_date DATE NOT NULL DEFAULT CURRENT_DATE,

    reason TEXT,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien claim_id -> claims.id ; le parent vient de 024_claims.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_replacement_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_replacement_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    -- Lien order_item_id -> order_items.id ; le parent vient de 013_order_items.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_replacement_order_item
        FOREIGN KEY (order_item_id)
        REFERENCES order_items(id)
        ON DELETE RESTRICT,

    -- Lien product_id -> products.id ; le parent vient de 008_products.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_replacement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_replacement_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_replacement_claimed_quantity
        CHECK (claimed_quantity > 0),

    CONSTRAINT chk_replacement_quantity
        CHECK (replacement_quantity > 0)
);

