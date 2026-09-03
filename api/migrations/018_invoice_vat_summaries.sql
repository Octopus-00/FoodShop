-- Lecture pédagogique — Récapitulatif par taux de TVA pour chaque facture.
-- Dépendances : 016_invoices.sql (invoices).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- NUMERIC(5,2) conserve un taux décimal exact avec 2 chiffres après la virgule.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- UNIQUE(invoice_id, vat_rate) limite à une ligne par facture et taux.

CREATE TABLE invoice_vat_summaries (
    id BIGSERIAL PRIMARY KEY,

    invoice_id BIGINT NOT NULL,

    vat_rate NUMERIC(5,2) NOT NULL,

    taxable_base_cents INTEGER NOT NULL,

    vat_amount_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien invoice_id -> invoices.id ; le parent vient de 016_invoices.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_invoice_vat_summary_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_invoice_vat_summary_rate
        CHECK (vat_rate >= 0),

    CONSTRAINT chk_invoice_vat_summary_base
        CHECK (taxable_base_cents >= 0),

    CONSTRAINT chk_invoice_vat_summary_amount
        CHECK (vat_amount_cents >= 0),

    CONSTRAINT uq_invoice_vat_summary_rate
        UNIQUE (invoice_id, vat_rate)
);

