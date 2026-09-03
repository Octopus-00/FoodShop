-- Lecture pédagogique — Livraisons, retours ou ajustements de caisses pour un client et éventuellement une commande.
-- Dépendances : 002_types.sql (enums : crate_movement_type); 003_users.sql (users); 012_orders.sql (orders); 022_crate_types.sql (crate_types).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- La nature du mouvement donne son sens à une quantité strictement positive.

CREATE TABLE crate_movements (
    id BIGSERIAL PRIMARY KEY,

    customer_user_id BIGINT NOT NULL,

    order_id BIGINT,

    crate_type_id BIGINT NOT NULL,

    movement_type crate_movement_type NOT NULL,

    quantity NUMERIC(12,3) NOT NULL,

    reason TEXT,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien customer_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_crate_movement_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_crate_movement_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE SET NULL,

    -- Lien crate_type_id -> crate_types.id ; le parent vient de 022_crate_types.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_crate_movement_type
        FOREIGN KEY (crate_type_id)
        REFERENCES crate_types(id)
        ON DELETE RESTRICT,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_crate_movement_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_crate_movement_quantity
        CHECK (quantity > 0)
);

