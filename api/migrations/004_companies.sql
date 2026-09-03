-- Lecture pédagogique — Entreprises clientes : identité et coordonnées de facturation ou de livraison.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- PRIMARY KEY crée un index unique.
-- ============================================================
-- FoodShop
-- Migration 004
-- Entreprises
-- ============================================================


CREATE TABLE companies (
    id BIGSERIAL PRIMARY KEY,

    company_name VARCHAR(255) NOT NULL,

    address VARCHAR(255) NOT NULL,
    postal_code VARCHAR(20) NOT NULL,
    locality VARCHAR(100) NOT NULL,
    country VARCHAR(100) NOT NULL,

    phone VARCHAR(50),
    email VARCHAR(255),

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

