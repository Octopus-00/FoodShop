-- Lecture pédagogique — Association entre entreprises et utilisateurs autorisés à agir comme employés.
-- Dépendances : 004_companies.sql (companies); 003_users.sql (users).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- Types entiers présents : BIGINT (64 bits).
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les deux clés étrangères forment une relation plusieurs-à-plusieurs entre users et companies.
-- UNIQUE(company_id, employee_user_id) interdit de répéter le même couple.
-- La clé vers users ne vérifie pas à elle seule que son rôle vaut EMPLOYEE.
-- ============================================================
-- FoodShop
-- Migration 005
-- Autorisations employés ↔ entreprises
-- ============================================================


CREATE TABLE company_employee_permissions (
    id BIGSERIAL PRIMARY KEY,

    company_id BIGINT NOT NULL,
    employee_user_id BIGINT NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien company_id -> companies.id ; le parent vient de 004_companies.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_permission_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id)
        ON DELETE CASCADE,

    -- Lien employee_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE CASCADE supprime aussi ces lignes enfants.
    CONSTRAINT fk_permission_employee
        FOREIGN KEY (employee_user_id)
        REFERENCES users(id)
        ON DELETE CASCADE,

    CONSTRAINT uq_company_employee
        UNIQUE (company_id, employee_user_id)
);

