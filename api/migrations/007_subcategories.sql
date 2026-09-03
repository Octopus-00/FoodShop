-- Lecture pédagogique — Sous-catégories rattachées chacune à une catégorie principale.
-- Dépendances : 006_categories.sql (categories).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- Types entiers présents : BIGINT (64 bits).
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- PRIMARY KEY crée un index unique. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- ============================================================
-- FoodShop
-- Migration 007
-- Sous-catégories
-- ============================================================


CREATE TABLE subcategories (
    id BIGSERIAL PRIMARY KEY,

    category_id BIGINT NOT NULL,

    name VARCHAR(255) NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien category_id -> categories.id ; le parent vient de 006_categories.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_subcategory_category
        FOREIGN KEY (category_id)
        REFERENCES categories(id)
        ON DELETE RESTRICT
);

