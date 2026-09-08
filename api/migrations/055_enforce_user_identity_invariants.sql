-- Lecture pédagogique — Invariants d'identité des utilisateurs FoodShop.
-- Dépendances : 002_types.sql définit user_role/customer_type ; 003_users.sql
-- crée users ; 043/044 protègent déjà les comptes principaux des entreprises.
-- Cette migration forward ne touche ni aux mots de passe, ni aux sessions, ni
-- aux snapshots historiques Orders/Invoices.
-- ============================================================
-- FoodShop
-- Migration 055
-- Matrice rôle/type et email canonique
-- ============================================================


-- Les gardes précèdent toute écriture. RAISE EXCEPTION annule entièrement la
-- transaction du Migration Runner si une donnée ambiguë ou incompatible existe.
DO $$
BEGIN
    -- USER accepte INDIVIDUAL ou COMPANY. EMPLOYEE et ADMIN doivent être
    -- INDIVIDUAL. Les casts utilisent exactement les enums créés par 002.
    IF EXISTS (
        SELECT 1
        FROM users
        WHERE role <> 'USER'::user_role
          AND customer_type <> 'INDIVIDUAL'::customer_type
    ) THEN
        RAISE EXCEPTION 'cannot enforce user role/customer type matrix: invalid combination exists'
            USING ERRCODE = 'check_violation';
    END IF;

    -- Les espaces périphériques sont invalides : la migration refuse de choisir
    -- silencieusement si leur suppression changerait une identité existante.
    IF EXISTS (
        SELECT 1
        FROM users
        WHERE email <> BTRIM(email)
    ) THEN
        RAISE EXCEPTION 'cannot canonicalize user emails: surrounding whitespace exists'
            USING ERRCODE = 'check_violation';
    END IF;

    -- GROUP BY LOWER(email) rassemble les variantes de casse. Plus d'une ligne
    -- dans un groupe rendrait la conversion en minuscules ambiguë.
    IF EXISTS (
        SELECT 1
        FROM users
        GROUP BY LOWER(email)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'cannot canonicalize user emails: case-insensitive collision exists'
            USING ERRCODE = 'unique_violation';
    END IF;
END;
$$;

-- LOWER produit la représentation canonique officielle. Le WHERE évite de
-- réécrire les lignes déjà conformes et conserve leurs autres colonnes intactes.
UPDATE users
SET email = LOWER(email)
WHERE email <> LOWER(email);

-- La contrainte historique garantissait seulement l'unicité sensible à la
-- casse. Elle devient redondante avec l'index fonctionnel créé plus bas.
ALTER TABLE users
    DROP CONSTRAINT users_email_key;

-- Cette CHECK matérialise la matrice métier : les deux types restent possibles
-- pour USER, tandis qu'EMPLOYEE et ADMIN exigent INDIVIDUAL.
ALTER TABLE users
    ADD CONSTRAINT chk_users_role_customer_type
        CHECK (
            role = 'USER'::user_role
            OR customer_type = 'INDIVIDUAL'::customer_type
        );

-- PostgreSQL garantit ici la représentation, pas toute la syntaxe email :
-- celle-ci reste validée par la primitive Go commune fondée sur net/mail.
-- BTRIM interdit les espaces périphériques et <> '' interdit l'adresse vide.
ALTER TABLE users
    ADD CONSTRAINT chk_users_email_canonical
        CHECK (
            email <> ''
            AND email = BTRIM(email)
            AND email = LOWER(email)
        );

-- Un index UNIQUE sur l'expression LOWER(email) interdit deux variantes de
-- casse concurrentes. Les doubles parenthèses délimitent l'expression indexée.
CREATE UNIQUE INDEX uq_users_email_lower
    ON users ((LOWER(email)));
