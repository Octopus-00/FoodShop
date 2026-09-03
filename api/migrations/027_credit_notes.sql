-- Lecture pédagogique — Avoirs : montant initial et solde restant liés à une réclamation.
-- Dépendances : 024_claims.sql (claims); 012_orders.sql (orders); 016_invoices.sql (invoices); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les CHECK imposent 0 <= solde restant <= montant initial et un montant initial positif.

CREATE TABLE credit_notes (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    order_id BIGINT NOT NULL,

    invoice_id BIGINT,

    initial_amount_cents INTEGER NOT NULL,

    remaining_amount_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    -- Lien claim_id -> claims.id ; le parent vient de 024_claims.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_credit_note_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE RESTRICT,

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_credit_note_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    -- Lien invoice_id -> invoices.id ; le parent vient de 016_invoices.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_credit_note_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_credit_note_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_credit_note_initial_amount
        CHECK (initial_amount_cents > 0),

    CONSTRAINT chk_credit_note_remaining_amount
        CHECK (remaining_amount_cents >= 0),

    CONSTRAINT chk_credit_note_remaining_lte_initial
        CHECK (remaining_amount_cents <= initial_amount_cents)
);

