-- Lecture pédagogique — Réclamations portant sur une ligne de commande, leur motif et leur résolution.
-- Dépendances : 002_types.sql (enums : claim_reason, claim_status); 012_orders.sql (orders); 013_order_items.sql (order_items); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Une raison OTHER exige une description non vide après TRIM (suppression des espaces aux extrémités).
-- Les clés étrangères séparées ne garantissent pas que order_item_id appartient à order_id.

CREATE TABLE claims (
    id BIGSERIAL PRIMARY KEY,

    order_id BIGINT NOT NULL,

    order_item_id BIGINT NOT NULL,

    customer_user_id BIGINT NOT NULL,

    reason claim_reason NOT NULL,

    description TEXT,

    status claim_status NOT NULL DEFAULT 'OPEN',

    claimed_quantity NUMERIC(12,3) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    resolved_at TIMESTAMPTZ,

    resolved_by_user_id BIGINT,

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_claim_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    -- Lien order_item_id -> order_items.id ; le parent vient de 013_order_items.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_claim_order_item
        FOREIGN KEY (order_item_id)
        REFERENCES order_items(id)
        ON DELETE RESTRICT,

    -- Lien customer_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_claim_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    -- Lien resolved_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_claim_resolved_by
        FOREIGN KEY (resolved_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_claim_quantity
        CHECK (claimed_quantity > 0),

    CONSTRAINT chk_claim_other_description
        CHECK (
            reason <> 'OTHER'
            OR (
                description IS NOT NULL
                AND LENGTH(TRIM(description)) > 0
            )
        )
);

