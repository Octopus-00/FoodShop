-- Lecture pédagogique — Utilisations d’avoirs pour régler des factures, avec montant et auteur.
-- Dépendances : 027_credit_notes.sql (credit_notes); 016_invoices.sql (invoices); 003_users.sql (users).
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
-- L’insertion d’une utilisation ne décrémente pas automatiquement le solde de credit_notes.

CREATE TABLE credit_note_usages (
    id BIGSERIAL PRIMARY KEY,

    credit_note_id BIGINT NOT NULL,

    invoice_id BIGINT NOT NULL,

    amount_cents INTEGER NOT NULL,

    used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    -- Lien credit_note_id -> credit_notes.id ; le parent vient de 027_credit_notes.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_credit_note_usage_credit_note
        FOREIGN KEY (credit_note_id)
        REFERENCES credit_notes(id)
        ON DELETE RESTRICT,

    -- Lien invoice_id -> invoices.id ; le parent vient de 016_invoices.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_credit_note_usage_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE RESTRICT,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_credit_note_usage_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_credit_note_usage_amount
        CHECK (amount_cents > 0)
);

