-- Lecture pédagogique — Détail facturé : produit, quantité, prix et montants HT, TVA et TTC.
-- Dépendances : 016_invoices.sql (invoices); 008_products.sql (products); 015_tax_categories.sql (tax_categories).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- NUMERIC(5,2) conserve un taux décimal exact avec 2 chiffres après la virgule.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les informations produit et le taux sont copiés pour conserver le contexte de facturation.

CREATE TABLE invoice_items (
    id BIGSERIAL PRIMARY KEY,

    invoice_id BIGINT NOT NULL,

    product_id BIGINT,

    tax_category_id BIGINT,

    product_reference VARCHAR(50),
    product_name VARCHAR(255) NOT NULL,
    product_detail VARCHAR(255),
    origin VARCHAR(100),

    quantity NUMERIC(12,3) NOT NULL,

    unit_price_cents INTEGER NOT NULL,

    vat_rate NUMERIC(5,2) NOT NULL,

    total_ht_cents INTEGER NOT NULL,

    total_vat_cents INTEGER NOT NULL,

    total_ttc_cents INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien invoice_id -> invoices.id ; le parent vient de 016_invoices.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_invoice_item_invoice
        FOREIGN KEY (invoice_id)
        REFERENCES invoices(id)
        ON DELETE CASCADE,

    -- Lien product_id -> products.id ; le parent vient de 008_products.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_invoice_item_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL,

    -- Lien tax_category_id -> tax_categories.id ; le parent vient de 015_tax_categories.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_invoice_item_tax_category
        FOREIGN KEY (tax_category_id)
        REFERENCES tax_categories(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_invoice_item_quantity
        CHECK (quantity > 0),

    CONSTRAINT chk_invoice_item_unit_price
        CHECK (unit_price_cents >= 0),

    CONSTRAINT chk_invoice_item_vat_rate
        CHECK (vat_rate >= 0),

    CONSTRAINT chk_invoice_item_total_ht
        CHECK (total_ht_cents >= 0),

    CONSTRAINT chk_invoice_item_total_vat
        CHECK (total_vat_cents >= 0),

    CONSTRAINT chk_invoice_item_total_ttc
        CHECK (total_ttc_cents >= 0)
);

