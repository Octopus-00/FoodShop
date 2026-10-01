-- Migration 079 : installe la taxonomie INDIVIDUAL validée du catalogue FoodShop.
-- Les noms FR restent dans categories/subcategories ; DE/IT/EN restent dans
-- les tables de traduction introduites par 077. Aucun identifiant de séquence
-- n'est supposé stable entre environnements.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = '077_add_taxonomy_translations')
       OR NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = '078_load_taxonomy_translations') THEN
        RAISE EXCEPTION 'migration 079: migrations 077 and 078 must be applied first';
    END IF;

    IF to_regclass('categories') IS NULL
       OR to_regclass('subcategories') IS NULL
       OR to_regclass('category_translations') IS NULL
       OR to_regclass('subcategory_translations') IS NULL
       OR to_regclass('products') IS NULL
       OR to_regclass('catalog_product_publications') IS NULL THEN
        RAISE EXCEPTION 'migration 079: required catalog tables are missing';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM (VALUES
            ('categories', 'id'), ('categories', 'name'), ('categories', 'active'),
            ('categories', 'customer_type'), ('categories', 'display_order'), ('categories', 'icon_key'),
            ('subcategories', 'id'), ('subcategories', 'category_id'), ('subcategories', 'name'),
            ('subcategories', 'active'), ('subcategories', 'customer_type'), ('subcategories', 'display_order'),
            ('category_translations', 'category_id'), ('category_translations', 'language'),
            ('category_translations', 'name'), ('subcategory_translations', 'subcategory_id'),
            ('subcategory_translations', 'language'), ('subcategory_translations', 'name'),
            ('products', 'id'), ('catalog_product_publications', 'id')
        ) AS required(table_name, column_name)
        WHERE NOT EXISTS (
            SELECT 1
            FROM information_schema.columns AS actual
            WHERE actual.table_schema = current_schema()
              AND actual.table_name = required.table_name
              AND actual.column_name = required.column_name
        )
    ) THEN
        RAISE EXCEPTION 'migration 079: required taxonomy columns are missing';
    END IF;
END
$$;

DO $$
DECLARE
    category_count BIGINT;
    subcategory_count BIGINT;
    category_translation_count BIGINT;
    subcategory_translation_count BIGINT;
    product_count BIGINT;
    publication_count BIGINT;
BEGIN
    SELECT COUNT(*) INTO category_count FROM categories;
    SELECT COUNT(*) INTO subcategory_count FROM subcategories;
    SELECT COUNT(*) INTO category_translation_count FROM category_translations;
    SELECT COUNT(*) INTO subcategory_translation_count FROM subcategory_translations;
    SELECT COUNT(*) INTO product_count FROM products;
    SELECT COUNT(*) INTO publication_count FROM catalog_product_publications;

    IF category_count <> 0 OR subcategory_count <> 0
       OR category_translation_count <> 0 OR subcategory_translation_count <> 0
       OR product_count <> 0 OR publication_count <> 0 THEN
        RAISE EXCEPTION
            'migration 079: catalog must be empty (categories=%, subcategories=%, category_translations=%, subcategory_translations=%, products=%, publications=%)',
            category_count, subcategory_count, category_translation_count,
            subcategory_translation_count, product_count, publication_count;
    END IF;
END
$$;

CREATE TEMP TABLE taxonomy_079_categories (
    customer_type customer_type NOT NULL,
    fr_name VARCHAR(255) NOT NULL,
    de_name VARCHAR(255) NOT NULL,
    it_name VARCHAR(255) NOT NULL,
    en_name VARCHAR(255) NOT NULL,
    icon_key VARCHAR(50) NOT NULL,
    display_order INTEGER NOT NULL,
    active BOOLEAN NOT NULL,
    PRIMARY KEY (customer_type, fr_name),
    UNIQUE (customer_type, display_order)
) ON COMMIT DROP;

INSERT INTO taxonomy_079_categories
    (customer_type, fr_name, de_name, it_name, en_name, icon_key, display_order, active)
VALUES
    ('INDIVIDUAL', 'ÉPICERIE', 'Lebensmittel', 'Alimentari', 'Groceries', 'grocery', 1, TRUE),
    ('INDIVIDUAL', 'PRODUITS FRAIS', 'Frischeprodukte', 'Prodotti freschi', 'Fresh products', 'dairy', 2, TRUE),
    ('INDIVIDUAL', 'BOULANGERIE & PÂTISSERIE', 'Brot & Backwaren', 'Pane & pasticceria', 'Bakery & pastries', 'generic-category', 3, TRUE),
    ('INDIVIDUAL', 'BISCUITS & SUCRERIES', 'Kekse & Süsswaren', 'Biscotti & dolci', 'Biscuits & sweets', 'generic-category', 4, TRUE),
    ('INDIVIDUAL', 'SNACKS & APÉRITIFS', 'Snacks & Apéro', 'Snack & aperitivi', 'Snacks & savoury bites', 'generic-category', 5, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Alkoholfreie Getränke', 'Bevande analcoliche', 'Non-alcoholic drinks', 'drinks', 6, TRUE),
    ('INDIVIDUAL', 'HYGIÈNE & MAISON', 'Körperpflege & Haushalt', 'Igiene & casa', 'Personal care & household', 'cleaning', 7, TRUE);

CREATE TEMP TABLE taxonomy_079_subcategories (
    customer_type customer_type NOT NULL,
    parent_fr_name VARCHAR(255) NOT NULL,
    fr_name VARCHAR(255) NOT NULL,
    de_name VARCHAR(255) NOT NULL,
    it_name VARCHAR(255) NOT NULL,
    en_name VARCHAR(255) NOT NULL,
    display_order INTEGER NOT NULL,
    active BOOLEAN NOT NULL,
    PRIMARY KEY (customer_type, parent_fr_name, fr_name),
    UNIQUE (customer_type, parent_fr_name, display_order)
) ON COMMIT DROP;

INSERT INTO taxonomy_079_subcategories
    (customer_type, parent_fr_name, fr_name, de_name, it_name, en_name, display_order, active)
VALUES
    ('INDIVIDUAL', 'ÉPICERIE', 'Riz', 'Reis', 'Riso', 'Rice', 1, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Pâtes & nouilles', 'Teigwaren & Nudeln', 'Pasta & noodles', 'Pasta & noodles', 2, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Boulgour & Couscous', 'Bulgur & Couscous', 'Bulgur & couscous', 'Bulgur & couscous', 3, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Légumineuses', 'Hülsenfrüchte', 'Legumi', 'Pulses', 4, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Farines & semoules', 'Mehl & Griess', 'Farine & semole', 'Flour & semolina', 5, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Céréales & petit-déjeuner', 'Cerealien & Frühstück', 'Cereali & colazione', 'Cereals & breakfast', 6, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Épices & assaisonnements', 'Gewürze & Würzmittel', 'Spezie & condimenti', 'Spices & seasonings', 7, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Sauces & condiments', 'Saucen & Würzmittel', 'Salse & condimenti', 'Sauces & condiments', 8, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Huiles', 'Öle', 'Oli', 'Oils', 9, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Vinaigres', 'Essige', 'Aceti', 'Vinegars', 10, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Tomates & concentrés', 'Tomaten & Tomatenmark', 'Pomodori & concentrati', 'Tomatoes & tomato paste', 11, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Pickles & légumes marinés', 'Pickles & eingelegtes Gemüse', 'Sottaceti & verdure marinate', 'Pickles & marinated vegetables', 12, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Olives', 'Oliven', 'Olive', 'Olives', 13, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Conserves & légumes', 'Gemüsekonserven', 'Verdure in scatola', 'Canned vegetables', 14, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Poissons & fruits de mer en conserve', 'Fisch- & Meeresfrüchtekonserven', 'Pesce e frutti di mare in scatola', 'Canned fish & seafood', 15, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Conserves & plats préparés', 'Konserven & Fertiggerichte', 'Conserve & piatti pronti', 'Canned food & ready meals', 16, TRUE),
    ('INDIVIDUAL', 'ÉPICERIE', 'Aides culinaires & ingrédients', 'Kochhilfen & Zutaten', 'Preparati da cucina & ingredienti', 'Cooking aids & ingredients', 17, TRUE),
    ('INDIVIDUAL', 'PRODUITS FRAIS', 'Lait & produits laitiers', 'Milch & Milchprodukte', 'Latte & latticini', 'Milk & dairy products', 1, TRUE),
    ('INDIVIDUAL', 'PRODUITS FRAIS', 'Fromages', 'Käse', 'Formaggi', 'Cheese', 2, TRUE),
    ('INDIVIDUAL', 'PRODUITS FRAIS', 'Charcuterie & saucisses', 'Wurstwaren & Würste', 'Salumi & salsicce', 'Cold cuts & sausages', 3, TRUE),
    ('INDIVIDUAL', 'BOULANGERIE & PÂTISSERIE', 'Pains & galettes', 'Brot & Fladenbrot', 'Pane & focacce', 'Bread & flatbreads', 1, TRUE),
    ('INDIVIDUAL', 'BOULANGERIE & PÂTISSERIE', 'Pâtisseries & gâteaux', 'Gebäck & Kuchen', 'Pasticceria & torte', 'Pastries & cakes', 2, TRUE),
    ('INDIVIDUAL', 'BISCUITS & SUCRERIES', 'Biscuits & gaufrettes', 'Kekse & Waffeln', 'Biscotti & wafer', 'Biscuits & wafers', 1, TRUE),
    ('INDIVIDUAL', 'BISCUITS & SUCRERIES', 'Chocolats & confiseries', 'Schokolade & Süsswaren', 'Cioccolato & dolciumi', 'Chocolate & confectionery', 2, TRUE),
    ('INDIVIDUAL', 'BISCUITS & SUCRERIES', 'Confitures, miel & douceurs', 'Konfitüren, Honig & Süsses', 'Confetture, miele & dolci', 'Jams, honey & sweets', 3, TRUE),
    ('INDIVIDUAL', 'BISCUITS & SUCRERIES', 'Préparations desserts', 'Dessertmischungen', 'Preparati per dessert', 'Dessert mixes', 4, TRUE),
    ('INDIVIDUAL', 'SNACKS & APÉRITIFS', 'Chips & snacks salés', 'Chips & salzige Snacks', 'Patatine & snack salati', 'Crisps & savoury snacks', 1, TRUE),
    ('INDIVIDUAL', 'SNACKS & APÉRITIFS', 'Fruits secs & graines', 'Trockenfrüchte & Samen', 'Frutta secca & semi', 'Dried fruit & seeds', 2, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Eaux', 'Wasser', 'Acque', 'Water', 1, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Sodas & boissons rafraîchissantes', 'Limonaden & Erfrischungsgetränke', 'Bibite gassate & bevande rinfrescanti', 'Soft drinks & refreshments', 2, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Jus & nectars', 'Säfte & Nektare', 'Succhi & nettari', 'Juices & nectars', 3, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Café', 'Kaffee', 'Caffè', 'Coffee', 4, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Thé & infusions', 'Tee & Aufgüsse', 'Tè & infusi', 'Tea & infusions', 5, TRUE),
    ('INDIVIDUAL', 'BOISSONS SANS ALCOOL', 'Ayran & boissons lactées', 'Ayran & Milchgetränke', 'Ayran & bevande a base di latte', 'Ayran & milk drinks', 6, TRUE),
    ('INDIVIDUAL', 'HYGIÈNE & MAISON', 'Hygiène & soins corporels', 'Körperpflege & Hygiene', 'Igiene & cura del corpo', 'Personal hygiene & care', 1, TRUE),
    ('INDIVIDUAL', 'HYGIÈNE & MAISON', 'Entretien ménager', 'Haushaltsreinigung', 'Pulizia della casa', 'Household cleaning', 2, TRUE);

DO $$
BEGIN
    IF (SELECT COUNT(*) FROM taxonomy_079_categories) <> 7
       OR (SELECT COUNT(*) FROM taxonomy_079_subcategories) <> 36 THEN
        RAISE EXCEPTION 'migration 079: authority cardinality is invalid';
    END IF;
END
$$;

INSERT INTO categories (name, active, customer_type, display_order, icon_key)
SELECT fr_name, active, customer_type, display_order, icon_key
FROM taxonomy_079_categories
ORDER BY display_order;

INSERT INTO subcategories (category_id, name, active, customer_type, display_order)
SELECT category.id, expected.fr_name, expected.active, expected.customer_type, expected.display_order
FROM taxonomy_079_subcategories AS expected
JOIN categories AS category
  ON category.customer_type = expected.customer_type
 AND category.name = expected.parent_fr_name
ORDER BY category.display_order, expected.display_order;

INSERT INTO category_translations (category_id, language, name)
SELECT category.id, translation.language, translation.name
FROM taxonomy_079_categories AS expected
JOIN categories AS category
  ON category.customer_type = expected.customer_type
 AND category.name = expected.fr_name
CROSS JOIN LATERAL (
    VALUES ('de'::VARCHAR(2), expected.de_name),
           ('it'::VARCHAR(2), expected.it_name),
           ('en'::VARCHAR(2), expected.en_name)
) AS translation(language, name)
ORDER BY category.id, translation.language;

INSERT INTO subcategory_translations (subcategory_id, language, name)
SELECT subcategory.id, translation.language, translation.name
FROM taxonomy_079_subcategories AS expected
JOIN categories AS category
  ON category.customer_type = expected.customer_type
 AND category.name = expected.parent_fr_name
JOIN subcategories AS subcategory
  ON subcategory.customer_type = expected.customer_type
 AND subcategory.category_id = category.id
 AND subcategory.name = expected.fr_name
CROSS JOIN LATERAL (
    VALUES ('de'::VARCHAR(2), expected.de_name),
           ('it'::VARCHAR(2), expected.it_name),
           ('en'::VARCHAR(2), expected.en_name)
) AS translation(language, name)
ORDER BY subcategory.id, translation.language;

DO $$
BEGIN
    IF (SELECT COUNT(*) FROM categories) <> 7
       OR (SELECT COUNT(*) FROM subcategories) <> 36
       OR (SELECT COUNT(*) FROM category_translations) <> 21
       OR (SELECT COUNT(*) FROM subcategory_translations) <> 108 THEN
        RAISE EXCEPTION 'migration 079: final cardinality is invalid';
    END IF;

    IF (SELECT COUNT(*) FROM category_translations WHERE language = 'de') <> 7
       OR (SELECT COUNT(*) FROM category_translations WHERE language = 'it') <> 7
       OR (SELECT COUNT(*) FROM category_translations WHERE language = 'en') <> 7
       OR (SELECT COUNT(*) FROM subcategory_translations WHERE language = 'de') <> 36
       OR (SELECT COUNT(*) FROM subcategory_translations WHERE language = 'it') <> 36
       OR (SELECT COUNT(*) FROM subcategory_translations WHERE language = 'en') <> 36 THEN
        RAISE EXCEPTION 'migration 079: final translation language cardinality is invalid';
    END IF;

    IF EXISTS (SELECT 1 FROM categories WHERE customer_type <> 'INDIVIDUAL' OR NOT active)
       OR EXISTS (SELECT 1 FROM subcategories WHERE customer_type <> 'INDIVIDUAL' OR NOT active)
       OR EXISTS (SELECT 1 FROM category_translations WHERE language NOT IN ('de', 'it', 'en'))
       OR EXISTS (SELECT 1 FROM subcategory_translations WHERE language NOT IN ('de', 'it', 'en')) THEN
        RAISE EXCEPTION 'migration 079: final audience, active state, or language set is invalid';
    END IF;

    IF EXISTS (
        (SELECT customer_type, name, active, display_order, icon_key FROM categories)
        EXCEPT
        (SELECT customer_type, fr_name, active, display_order, icon_key FROM taxonomy_079_categories)
    ) OR EXISTS (
        (SELECT customer_type, fr_name, active, display_order, icon_key FROM taxonomy_079_categories)
        EXCEPT
        (SELECT customer_type, name, active, display_order, icon_key FROM categories)
    ) THEN
        RAISE EXCEPTION 'migration 079: Category data differs from authority';
    END IF;

    IF EXISTS (
        (SELECT subcategory.customer_type, parent.name, subcategory.name, subcategory.active, subcategory.display_order
         FROM subcategories AS subcategory
         JOIN categories AS parent ON parent.id = subcategory.category_id)
        EXCEPT
        (SELECT customer_type, parent_fr_name, fr_name, active, display_order FROM taxonomy_079_subcategories)
    ) OR EXISTS (
        (SELECT customer_type, parent_fr_name, fr_name, active, display_order FROM taxonomy_079_subcategories)
        EXCEPT
        (SELECT subcategory.customer_type, parent.name, subcategory.name, subcategory.active, subcategory.display_order
         FROM subcategories AS subcategory
         JOIN categories AS parent ON parent.id = subcategory.category_id)
    ) THEN
        RAISE EXCEPTION 'migration 079: Subcategory data differs from authority';
    END IF;

    IF EXISTS (
        (SELECT category.customer_type, category.name, translation.language, translation.name
         FROM category_translations AS translation
         JOIN categories AS category ON category.id = translation.category_id)
        EXCEPT
        (SELECT expected.customer_type, expected.fr_name, translated.language, translated.name
         FROM taxonomy_079_categories AS expected
         CROSS JOIN LATERAL (VALUES
             ('de'::VARCHAR(2), expected.de_name), ('it'::VARCHAR(2), expected.it_name), ('en'::VARCHAR(2), expected.en_name)
         ) AS translated(language, name))
    ) OR EXISTS (
        (SELECT expected.customer_type, expected.fr_name, translated.language, translated.name
         FROM taxonomy_079_categories AS expected
         CROSS JOIN LATERAL (VALUES
             ('de'::VARCHAR(2), expected.de_name), ('it'::VARCHAR(2), expected.it_name), ('en'::VARCHAR(2), expected.en_name)
         ) AS translated(language, name))
        EXCEPT
        (SELECT category.customer_type, category.name, translation.language, translation.name
         FROM category_translations AS translation
         JOIN categories AS category ON category.id = translation.category_id)
    ) THEN
        RAISE EXCEPTION 'migration 079: Category translations differ from authority';
    END IF;

    IF EXISTS (
        (SELECT subcategory.customer_type, parent.name, subcategory.name, translation.language, translation.name
         FROM subcategory_translations AS translation
         JOIN subcategories AS subcategory ON subcategory.id = translation.subcategory_id
         JOIN categories AS parent ON parent.id = subcategory.category_id)
        EXCEPT
        (SELECT expected.customer_type, expected.parent_fr_name, expected.fr_name, translated.language, translated.name
         FROM taxonomy_079_subcategories AS expected
         CROSS JOIN LATERAL (VALUES
             ('de'::VARCHAR(2), expected.de_name), ('it'::VARCHAR(2), expected.it_name), ('en'::VARCHAR(2), expected.en_name)
         ) AS translated(language, name))
    ) OR EXISTS (
        (SELECT expected.customer_type, expected.parent_fr_name, expected.fr_name, translated.language, translated.name
         FROM taxonomy_079_subcategories AS expected
         CROSS JOIN LATERAL (VALUES
             ('de'::VARCHAR(2), expected.de_name), ('it'::VARCHAR(2), expected.it_name), ('en'::VARCHAR(2), expected.en_name)
         ) AS translated(language, name))
        EXCEPT
        (SELECT subcategory.customer_type, parent.name, subcategory.name, translation.language, translation.name
         FROM subcategory_translations AS translation
         JOIN subcategories AS subcategory ON subcategory.id = translation.subcategory_id
         JOIN categories AS parent ON parent.id = subcategory.category_id)
    ) THEN
        RAISE EXCEPTION 'migration 079: Subcategory translations differ from authority';
    END IF;

    IF EXISTS (
        SELECT 1 FROM subcategories AS subcategory
        LEFT JOIN categories AS category
          ON category.customer_type = subcategory.customer_type
         AND category.id = subcategory.category_id
        WHERE category.id IS NULL
    ) OR EXISTS (
        SELECT 1 FROM category_translations AS translation
        LEFT JOIN categories AS category ON category.id = translation.category_id
        WHERE category.id IS NULL
    ) OR EXISTS (
        SELECT 1 FROM subcategory_translations AS translation
        LEFT JOIN subcategories AS subcategory ON subcategory.id = translation.subcategory_id
        WHERE subcategory.id IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 079: orphan taxonomy row detected';
    END IF;
END
$$;
