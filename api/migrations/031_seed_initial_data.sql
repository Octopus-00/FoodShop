-- Lecture pédagogique — insérer les données initiales de fonctionnement.
-- Dépendances : 019_store_settings.sql, 020_delivery_days.sql, 021_store_hours.sql,
-- 015_tax_categories.sql et 022_crate_types.sql créent les tables destinataires.
-- INSERT INTO nom (colonnes) choisit les colonnes ; VALUES fournit les valeurs dans le même ordre.
-- Plusieurs parenthèses séparées par des virgules insèrent plusieurs lignes.
-- Les colonnes omises utilisent leur DEFAULT, notamment identifiants et dates de création.
-- Les apostrophes délimitent du texte ou des valeurs converties en TIME ; TRUE/FALSE sont des BOOLEAN.
-- NULL représente une valeur absente, ici les horaires des jours fermés.
-- Les taux sont des décimaux et les valeurs de caisses sont des entiers en centimes.
-- Ces INSERT ne sont pas des mises à jour : les rejouer peut dupliquer des lignes ou violer UNIQUE.
-- Le Runner évite normalement ce rejeu grâce au nom de version dans schema_migrations.

-- =========================================================
-- 1. Paramètres du magasin
-- =========================================================

INSERT INTO store_settings (
    timezone,
    company_order_cutoff
)
VALUES (
    'Europe/Zurich',
    '10:00'
);


-- =========================================================
-- 2. Jours de livraison
-- ISO : 1 = lundi ... 7 = dimanche
-- Livraison : mardi et jeudi
-- =========================================================

INSERT INTO delivery_days (
    day_of_week,
    active
)
VALUES
    (1, FALSE),
    (2, TRUE),
    (3, FALSE),
    (4, TRUE),
    (5, FALSE),
    (6, FALSE),
    (7, FALSE);


-- =========================================================
-- 3. Horaires habituels du magasin
-- =========================================================

INSERT INTO store_hours (
    day_of_week,
    open_time,
    close_time,
    closed
)
VALUES
    (1, '08:00', '17:00', FALSE),
    (2, '08:00', '17:00', FALSE),
    (3, '08:00', '17:00', FALSE),
    (4, '08:00', '17:00', FALSE),
    (5, '08:00', '16:00', FALSE),
    (6, NULL, NULL, TRUE),
    (7, NULL, NULL, TRUE);


-- =========================================================
-- 4. Catégories TVA
-- =========================================================

INSERT INTO tax_categories (
    name,
    rate,
    active
)
VALUES
    ('TVA 0%', 0.00, TRUE),
    ('TVA taux réduit', 2.60, TRUE),
    ('TVA taux normal', 8.10, TRUE);


-- =========================================================
-- 5. Types de caisses
-- Valeurs en centimes CHF
-- =========================================================

INSERT INTO crate_types (
    name,
    unit_value_cents,
    active
)
VALUES
    ('IFCO LL', 320, TRUE),
    ('G1', 1000, TRUE),
    ('Palette', 1700, TRUE),
    ('Palox', 8000, TRUE);


