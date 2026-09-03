-- Lecture pédagogique — Événements datés d’une commande et utilisateur à leur origine.
-- Dépendances : 002_types.sql (enums : order_event_type); 012_orders.sql (orders); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Une ligne décrit un événement ; elle ne modifie pas automatiquement le statut de orders.

CREATE TABLE order_events (
    id BIGSERIAL PRIMARY KEY,

    order_id BIGINT NOT NULL,

    event_type order_event_type NOT NULL,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_order_event_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE CASCADE,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_order_event_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL
);

