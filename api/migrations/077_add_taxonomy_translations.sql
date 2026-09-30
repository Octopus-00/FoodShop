-- Migration 077 : prépare les libellés DE/IT/EN de la taxonomie publique.
-- Les colonnes categories.name et subcategories.name restent la source FR.

CREATE TABLE category_translations (
    category_id BIGINT NOT NULL,
    language VARCHAR(2) NOT NULL,
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT category_translations_pkey
        PRIMARY KEY (category_id, language),

    CONSTRAINT fk_category_translation_category
        FOREIGN KEY (category_id)
        REFERENCES categories (id)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,

    CONSTRAINT chk_category_translation_language
        CHECK (language IN ('de', 'it', 'en')),

    CONSTRAINT chk_category_translation_name_normalized
        CHECK (
            name = BTRIM(name)
            AND name <> ''
        )
);

CREATE TABLE subcategory_translations (
    subcategory_id BIGINT NOT NULL,
    language VARCHAR(2) NOT NULL,
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT subcategory_translations_pkey
        PRIMARY KEY (subcategory_id, language),

    CONSTRAINT fk_subcategory_translation_subcategory
        FOREIGN KEY (subcategory_id)
        REFERENCES subcategories (id)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,

    CONSTRAINT chk_subcategory_translation_language
        CHECK (language IN ('de', 'it', 'en')),

    CONSTRAINT chk_subcategory_translation_name_normalized
        CHECK (
            name = BTRIM(name)
            AND name <> ''
        )
);

-- L'icône doit rester stable quand le nom affiché devient localisé. La valeur
-- générique reproduit le fallback Angular actuel pour toute catégorie inconnue
-- et pour les futures catégories créées par l'Admin.
ALTER TABLE categories
    ADD COLUMN icon_key VARCHAR(50) NOT NULL DEFAULT 'generic-category';

UPDATE categories
SET icon_key = CASE name
    WHEN 'ÉPICERIE' THEN 'grocery'
    WHEN 'BIÈRES' THEN 'beer'
    WHEN 'BOISSONS' THEN 'drinks'
    WHEN 'FRUITS + LÉGUMES' THEN 'produce'
    WHEN 'FRUITS & LÉGUMES' THEN 'produce'
    WHEN 'SPIRITUEUX' THEN 'spirits'
    WHEN 'VIN' THEN 'wine'
    WHEN 'PRODUITS LAITIERS' THEN 'dairy'
    WHEN 'BOUCHERIE' THEN 'butcher'
    WHEN 'ENTRETIEN ET NETTOYAGE' THEN 'cleaning'
    WHEN 'CHARCUTERIE' THEN 'charcuterie'
    ELSE 'generic-category'
END;

ALTER TABLE categories
    ADD CONSTRAINT chk_categories_icon_key_normalized
        CHECK (
            icon_key = BTRIM(icon_key)
            AND icon_key ~ '^[a-z][a-z0-9-]*$'
        );
