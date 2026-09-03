-- Lecture pédagogique — Comptes utilisateurs : identité, coordonnées, rôle et catégorie de clientèle.
-- Dépendances : 002_types.sql (enums : customer_type, user_role).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- PRIMARY KEY et UNIQUE créent des index uniques.
-- password_hash est destiné à une empreinte de mot de passe ; le type TEXT ne vérifie pas son format.
-- Le numéro client facultatif est unique lorsqu’il est renseigné.
-- ============================================================
-- FoodShop
-- Migration 003
-- Utilisateurs
-- ============================================================


CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,

    customer_number VARCHAR(50) UNIQUE,

    email VARCHAR(255) NOT NULL UNIQUE,

    password_hash TEXT NOT NULL,

    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,

    phone VARCHAR(50),

    customer_type customer_type NOT NULL,
    role user_role NOT NULL,

    address VARCHAR(255),
    postal_code VARCHAR(20),
    locality VARCHAR(100),
    country VARCHAR(100),

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

