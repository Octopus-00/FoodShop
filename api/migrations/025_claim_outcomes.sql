-- Lecture pédagogique — Suite choisie pour une réclamation : remboursement, avoir ou remplacement.
-- Dépendances : 024_claims.sql (claims); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- 032_fix_claim_outcome_unique.sql ajoutera ensuite l’unicité de claim_id.
-- outcome_type est du texte contrôlé par CHECK, pas un enum PostgreSQL.

CREATE TABLE claim_outcomes (
    id BIGSERIAL PRIMARY KEY,

    claim_id BIGINT NOT NULL,

    outcome_type VARCHAR(30) NOT NULL,

    amount_cents INTEGER,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    created_by_user_id BIGINT,

    -- Lien claim_id -> claims.id ; le parent vient de 024_claims.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_claim_outcome_claim
        FOREIGN KEY (claim_id)
        REFERENCES claims(id)
        ON DELETE CASCADE,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_claim_outcome_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL,

    CONSTRAINT chk_claim_outcome_type
        CHECK (
            outcome_type IN (
                'REFUND',
                'CREDIT_NOTE',
                'REPLACEMENT'
            )
        ),

    CONSTRAINT chk_claim_outcome_amount
        CHECK (
            amount_cents IS NULL
            OR amount_cents >= 0
        )
);

