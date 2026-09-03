-- Lecture pédagogique — Catalogue : référence, désignation, unités, prix, TVA et seuil de stock des produits.
-- Dépendances : 002_types.sql (enums : product_unit); 006_categories.sql (categories); 007_subcategories.sql (subcategories).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- NUMERIC(12,3) est un décimal exact : 12 chiffres au total, dont 3 après la virgule.
-- NUMERIC(5,2) conserve un taux décimal exact avec 2 chiffres après la virgule.
-- Types entiers présents : INTEGER (32 bits), BIGINT (64 bits). Les *_cents stockent des montants en centimes.
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les deux clés catégorie/sous-catégorie sont vérifiées séparément ; leur cohérence mutuelle n’est pas imposée ici.
-- Les prix sont en centimes ; les quantités et poids autorisent des fractions.

CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,

    reference VARCHAR(50) NOT NULL UNIQUE,

    name VARCHAR(255) NOT NULL,

    detail VARCHAR(255),

    category_id BIGINT NOT NULL,

    subcategory_id BIGINT NOT NULL,

    price_cents INTEGER NOT NULL,

    unit product_unit NOT NULL,

    unit_quantity NUMERIC(12,3),

    unit_content_value NUMERIC(12,3),

    unit_content_unit product_unit,

    weight_kg NUMERIC(12,3),

    origin VARCHAR(100),

    image_path TEXT,

    tva_rate NUMERIC(5,2) NOT NULL,

    minimum_stock NUMERIC(12,3) NOT NULL DEFAULT 0,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien category_id -> categories.id ; le parent vient de 006_categories.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_product_category
        FOREIGN KEY (category_id)
        REFERENCES categories(id)
        ON DELETE RESTRICT,

    -- Lien subcategory_id -> subcategories.id ; le parent vient de 007_subcategories.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_product_subcategory
        FOREIGN KEY (subcategory_id)
        REFERENCES subcategories(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_product_price
        CHECK (price_cents >= 0),

    CONSTRAINT chk_product_tva
        CHECK (tva_rate >= 0),

    CONSTRAINT chk_product_minimum_stock
        CHECK (minimum_stock >= 0),

    CONSTRAINT chk_product_weight
        CHECK (weight_kg IS NULL OR weight_kg >= 0)
);

