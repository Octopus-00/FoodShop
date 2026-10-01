-- Migration 078 : charge les traductions DE/IT/EN validées de la taxonomie.
-- Les identités sont résolues par audience et noms FR exacts : aucun ID issu
-- d'une base particulière n'est supposé stable entre les environnements.

CREATE TEMP TABLE taxonomy_078_expected_categories (
    customer_type customer_type NOT NULL,
    fr_name VARCHAR(255) NOT NULL,
    de_name VARCHAR(255) NOT NULL,
    it_name VARCHAR(255) NOT NULL,
    en_name VARCHAR(255) NOT NULL,
    PRIMARY KEY (customer_type, fr_name)
) ON COMMIT DROP;

INSERT INTO taxonomy_078_expected_categories
    (customer_type, fr_name, de_name, it_name, en_name)
VALUES
    ('INDIVIDUAL', 'ÉPICERIE', 'Lebensmittel', 'Alimentari', 'Groceries'),
    ('INDIVIDUAL', 'BIÈRES', 'Biere', 'Birre', 'Beer'),
    ('INDIVIDUAL', 'BOISSONS', 'Getränke', 'Bevande', 'Beverages'),
    ('INDIVIDUAL', 'FRUITS + LÉGUMES', 'Obst + Gemüse', 'Frutta + verdura', 'Fruit + vegetables'),
    ('INDIVIDUAL', 'SPIRITUEUX', 'Spirituosen', 'Distillati', 'Spirits'),
    ('INDIVIDUAL', 'VIN', 'Wein', 'Vino', 'Wine'),
    ('INDIVIDUAL', 'PRODUITS LAITIERS', 'Milchprodukte', 'Latticini', 'Dairy products'),
    ('INDIVIDUAL', 'BOUCHERIE', 'Metzgerei', 'Macelleria', 'Meat'),
    ('INDIVIDUAL', 'ENTRETIEN ET NETTOYAGE', 'Haushalt & Reinigung', 'Casa e pulizia', 'Household & cleaning'),
    ('INDIVIDUAL', 'CHARCUTERIE', 'Wurstwaren', 'Salumi', 'Cold cuts'),
    ('COMPANY', 'FRUITS & LÉGUMES', 'Obst & Gemüse', 'Frutta e verdura', 'Fruit & vegetables');

CREATE TEMP TABLE taxonomy_078_expected_subcategories (
    customer_type customer_type NOT NULL,
    parent_fr_name VARCHAR(255) NOT NULL,
    fr_name VARCHAR(255) NOT NULL,
    de_name VARCHAR(255) NOT NULL,
    it_name VARCHAR(255) NOT NULL,
    en_name VARCHAR(255) NOT NULL,
    PRIMARY KEY (customer_type, parent_fr_name, fr_name)
) ON COMMIT DROP;

INSERT INTO taxonomy_078_expected_subcategories
    (customer_type, parent_fr_name, fr_name, de_name, it_name, en_name)
VALUES
    ('INDIVIDUAL', 'ÉPICERIE', 'Farines, riz, pâtes et légumineuses', 'Mehl, Reis, Teigwaren & Hülsenfrüchte', 'Farine, riso, pasta e legumi', 'Flour, rice, pasta & pulses'),
    ('INDIVIDUAL', 'ÉPICERIE', 'Épices, condiments et bouillons', 'Gewürze, Würzmittel & Bouillon', 'Spezie, condimenti e brodi', 'Spices, condiments & stock'),
    ('INDIVIDUAL', 'ÉPICERIE', 'Sauces, huiles et vinaigres', 'Saucen, Öle & Essig', 'Salse, oli e aceti', 'Sauces, oils & vinegars'),
    ('INDIVIDUAL', 'ÉPICERIE', 'Conserves, poissons et viandes', 'Fisch- & Fleischkonserven', 'Conserve di pesce e carne', 'Canned fish & meat'),
    ('INDIVIDUAL', 'ÉPICERIE', 'Conserves végétales', 'Gemüsekonserven', 'Conserve vegetali', 'Canned vegetables'),
    ('INDIVIDUAL', 'BOISSONS', 'Eaux minérales', 'Mineralwasser', 'Acque minerali', 'Mineral water'),
    ('INDIVIDUAL', 'BOISSONS', 'Sodas & Boissons Gazeuses', 'Limonaden & kohlensäurehaltige Getränke', 'Bibite e bevande gassate', 'Sodas & carbonated drinks'),
    ('INDIVIDUAL', 'BOISSONS', 'Thé froid', 'Eistee', 'Tè freddo', 'Iced tea'),
    ('INDIVIDUAL', 'BOISSONS', 'Jus de Fruits', 'Fruchtsäfte', 'Succhi di frutta', 'Fruit juices'),
    ('INDIVIDUAL', 'BIÈRES', 'Bière blonde', 'Helles Bier', 'Birra chiara', 'Blonde beer'),
    ('INDIVIDUAL', 'BIÈRES', 'Bières sans alcool', 'Alkoholfreie Biere', 'Birre analcoliche', 'Alcohol-free beer'),
    ('INDIVIDUAL', 'SPIRITUEUX', 'Spiritueux divers', 'Diverse Spirituosen', 'Distillati vari', 'Other spirits'),
    ('INDIVIDUAL', 'VIN', 'Vins blancs', 'Weissweine', 'Vini bianchi', 'White wines'),
    ('INDIVIDUAL', 'VIN', 'Vins rouges', 'Rotweine', 'Vini rossi', 'Red wines'),
    ('INDIVIDUAL', 'VIN', 'Vins rosés', 'Roséweine', 'Vini rosati', 'Rosé wines'),
    ('INDIVIDUAL', 'VIN', 'Vins mousseux', 'Schaumweine', 'Vini spumanti', 'Sparkling wines'),
    ('INDIVIDUAL', 'PRODUITS LAITIERS', 'Fromages', 'Käse', 'Formaggi', 'Cheese'),
    ('INDIVIDUAL', 'PRODUITS LAITIERS', 'Laits, yoghurts et boissons lactées', 'Milch, Joghurts & Milchgetränke', 'Latte, yogurt e bevande a base di latte', 'Milk, yogurts & milk drinks'),
    ('INDIVIDUAL', 'PRODUITS LAITIERS', 'Beurres, margarines et crêmes', 'Butter, Margarine & Rahm', 'Burro, margarina e panna', 'Butter, margarine & cream'),
    ('INDIVIDUAL', 'ENTRETIEN ET NETTOYAGE', 'Hygiène dentaire', 'Zahnpflege', 'Igiene orale', 'Oral care'),
    ('INDIVIDUAL', 'ENTRETIEN ET NETTOYAGE', 'Entretien maison', 'Haushaltspflege', 'Cura della casa', 'Household care'),
    ('COMPANY', 'FRUITS & LÉGUMES', 'LÉGUMES', 'Gemüse', 'Verdura', 'Vegetables'),
    ('COMPANY', 'FRUITS & LÉGUMES', 'POMMES DE TERRE', 'Kartoffeln', 'Patate', 'Potatoes'),
    ('COMPANY', 'FRUITS & LÉGUMES', 'TOMATES', 'Tomaten', 'Pomodori', 'Tomatoes');

CREATE TEMP TABLE taxonomy_078_load_state (
    should_load BOOLEAN NOT NULL
) ON COMMIT DROP;

INSERT INTO taxonomy_078_load_state (should_load)
SELECT CASE
    WHEN (SELECT COUNT(*) FROM categories) = 0
     AND (SELECT COUNT(*) FROM subcategories) = 0
    THEN FALSE
    ELSE TRUE
END;

DO $$
DECLARE
    load_data BOOLEAN;
    category_count BIGINT;
    subcategory_count BIGINT;
BEGIN
    SELECT should_load INTO load_data FROM taxonomy_078_load_state;
    IF NOT load_data THEN
        RETURN;
    END IF;

    IF EXISTS (
        SELECT 1
        FROM taxonomy_078_expected_categories AS expected
        JOIN categories AS category
          ON category.customer_type = expected.customer_type
         AND category.name = expected.fr_name
        GROUP BY expected.customer_type, expected.fr_name
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'migration 078: ambiguous expected Category';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM taxonomy_078_expected_categories AS expected
        WHERE NOT EXISTS (
            SELECT 1 FROM categories AS category
            WHERE category.customer_type = expected.customer_type
              AND category.name = expected.fr_name
        )
    ) THEN
        RAISE EXCEPTION 'migration 078: expected Category is missing';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM taxonomy_078_expected_subcategories AS expected
        JOIN categories AS parent
          ON parent.customer_type = expected.customer_type
         AND parent.name = expected.parent_fr_name
        WHERE NOT EXISTS (
            SELECT 1 FROM subcategories AS subcategory
            WHERE subcategory.customer_type = expected.customer_type
              AND subcategory.category_id = parent.id
              AND subcategory.name = expected.fr_name
        )
          AND EXISTS (
            SELECT 1 FROM subcategories AS subcategory
            WHERE subcategory.customer_type = expected.customer_type
              AND subcategory.name = expected.fr_name
        )
    ) THEN
        RAISE EXCEPTION 'migration 078: expected Subcategory has the wrong parent';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM taxonomy_078_expected_subcategories AS expected
        JOIN categories AS parent
          ON parent.customer_type = expected.customer_type
         AND parent.name = expected.parent_fr_name
        WHERE NOT EXISTS (
            SELECT 1 FROM subcategories AS subcategory
            WHERE subcategory.customer_type = expected.customer_type
              AND subcategory.category_id = parent.id
              AND subcategory.name = expected.fr_name
        )
    ) THEN
        RAISE EXCEPTION 'migration 078: expected Subcategory is missing';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM taxonomy_078_expected_subcategories AS expected
        JOIN categories AS parent
          ON parent.customer_type = expected.customer_type
         AND parent.name = expected.parent_fr_name
        JOIN subcategories AS subcategory
          ON subcategory.customer_type = expected.customer_type
         AND subcategory.category_id = parent.id
         AND subcategory.name = expected.fr_name
        GROUP BY expected.customer_type, expected.parent_fr_name, expected.fr_name
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'migration 078: ambiguous expected Subcategory';
    END IF;

    SELECT COUNT(*) INTO category_count FROM categories;
    SELECT COUNT(*) INTO subcategory_count FROM subcategories;
    IF category_count <> 11 OR subcategory_count <> 24 THEN
        RAISE EXCEPTION 'migration 078: expected 11 Categories and 24 Subcategories, found % and %',
            category_count, subcategory_count;
    END IF;

    IF EXISTS (SELECT 1 FROM category_translations)
       OR EXISTS (SELECT 1 FROM subcategory_translations) THEN
        RAISE EXCEPTION 'migration 078: translation tables must be empty';
    END IF;
END
$$;

INSERT INTO category_translations (category_id, language, name)
SELECT
    category.id,
    translation.language,
    translation.name
FROM taxonomy_078_expected_categories AS expected
JOIN categories AS category
  ON category.customer_type = expected.customer_type
 AND category.name = expected.fr_name
CROSS JOIN LATERAL (
    VALUES
        ('de'::VARCHAR(2), expected.de_name),
        ('it'::VARCHAR(2), expected.it_name),
        ('en'::VARCHAR(2), expected.en_name)
) AS translation(language, name)
WHERE (SELECT should_load FROM taxonomy_078_load_state)
ORDER BY category.id, translation.language;

INSERT INTO subcategory_translations (subcategory_id, language, name)
SELECT
    subcategory.id,
    translation.language,
    translation.name
FROM taxonomy_078_expected_subcategories AS expected
JOIN categories AS parent
  ON parent.customer_type = expected.customer_type
 AND parent.name = expected.parent_fr_name
JOIN subcategories AS subcategory
  ON subcategory.customer_type = expected.customer_type
 AND subcategory.category_id = parent.id
 AND subcategory.name = expected.fr_name
CROSS JOIN LATERAL (
    VALUES
        ('de'::VARCHAR(2), expected.de_name),
        ('it'::VARCHAR(2), expected.it_name),
        ('en'::VARCHAR(2), expected.en_name)
) AS translation(language, name)
WHERE (SELECT should_load FROM taxonomy_078_load_state)
ORDER BY subcategory.id, translation.language;

DO $$
DECLARE
    load_data BOOLEAN;
    category_translation_count BIGINT;
    subcategory_translation_count BIGINT;
BEGIN
    SELECT should_load INTO load_data FROM taxonomy_078_load_state;
    IF NOT load_data THEN
        RETURN;
    END IF;

    SELECT COUNT(*) INTO category_translation_count FROM category_translations;
    SELECT COUNT(*) INTO subcategory_translation_count FROM subcategory_translations;
    IF category_translation_count <> 33 OR subcategory_translation_count <> 72 THEN
        RAISE EXCEPTION 'migration 078: expected 33 Category and 72 Subcategory translations, found % and %',
            category_translation_count, subcategory_translation_count;
    END IF;
END
$$;
