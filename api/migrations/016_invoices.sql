-- Lecture pédagogique — En-têtes de facture associés aux commandes : coordonnées et totaux facturés.
-- Dépendances : 012_orders.sql (orders).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- BOOLEAN représente une valeur logique TRUE/FALSE.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- DATE conserve une date sans heure ; CURRENT_DATE désigne la date courante de la transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- UNIQUE(order_id) impose au plus une facture par commande.
-- locked est un indicateur métier ; il ne constitue pas un verrou PostgreSQL.
-- Les montants sont stockés : leur égalité arithmétique n’est pas vérifiée par ces CHECK.

CREATE TABLE invoices (
    id BIGSERIAL PRIMARY KEY,

    invoice_number VARCHAR(50) NOT NULL UNIQUE,

    order_id BIGINT NOT NULL UNIQUE,

    invoice_date DATE NOT NULL DEFAULT CURRENT_DATE,

    customer_number VARCHAR(50),
    customer_name VARCHAR(255) NOT NULL,
    customer_email VARCHAR(255),
    customer_phone VARCHAR(50),

    billing_address VARCHAR(255) NOT NULL,
    billing_postal_code VARCHAR(20) NOT NULL,
    billing_locality VARCHAR(100) NOT NULL,
    billing_country VARCHAR(100) NOT NULL,

    total_ht_cents INTEGER NOT NULL DEFAULT 0,

    total_vat_cents INTEGER NOT NULL DEFAULT 0,

    total_ttc_cents INTEGER NOT NULL DEFAULT 0,

    pdf_path TEXT,

    locked BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien order_id -> orders.id ; le parent vient de 012_orders.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_invoice_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_invoice_total_ht
        CHECK (total_ht_cents >= 0),

    CONSTRAINT chk_invoice_total_vat
        CHECK (total_vat_cents >= 0),

    CONSTRAINT chk_invoice_total_ttc
        CHECK (total_ttc_cents >= 0)
);

