-- Lecture pédagogique — Finalisation obligatoire du compte principal d'entreprise.
-- Dépendance : 043_add_company_main_account.sql ajoute la colonne, la clé étrangère,
-- l'unicité et les triggers qui valident le rôle et le type client.
-- Cette migration ne réalise aucun backfill et ne devine aucune association.
-- ============================================================
-- FoodShop
-- Migration 044
-- Compte principal obligatoire pour chaque entreprise
-- ============================================================


-- DO exécute un bloc PL/pgSQL anonyme avant la modification de nullabilité.
-- EXISTS s'arrête dès qu'une ligne correspondant à la condition est trouvée.
-- Si une entreprise n'a pas encore de compte principal, RAISE EXCEPTION
-- interrompt la migration avant SET NOT NULL : un backfill manuel est requis.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM companies
        WHERE main_account_user_id IS NULL
    ) THEN
        RAISE EXCEPTION 'cannot enforce companies.main_account_user_id NOT NULL: manual company main account backfill required'
            USING ERRCODE = 'not_null_violation';
    END IF;

    -- Cette seconde garde vérifie explicitement les relations déjà renseignées.
    -- La FK de 043 garantit normalement l'existence du User, et ses triggers
    -- protègent role/customer_type ; ce contrôle rend néanmoins la précondition
    -- de 044 autonome et refuse un état historique incohérent.
    IF EXISTS (
        SELECT 1
        FROM companies AS company
        LEFT JOIN users AS account
            ON account.id = company.main_account_user_id
        WHERE account.id IS NULL
           OR account.role <> 'USER'
           OR account.customer_type <> 'COMPANY'
    ) THEN
        RAISE EXCEPTION 'cannot enforce companies.main_account_user_id NOT NULL: inconsistent company main account relation'
            USING ERRCODE = 'check_violation';
    END IF;
END;
$$;

-- SET NOT NULL finalise la relation : toute entreprise doit désormais fournir
-- exactement un compte principal. La FK, ON DELETE RESTRICT, UNIQUE et les
-- triggers créés par 043 restent en place sans être recréés.
ALTER TABLE companies
    ALTER COLUMN main_account_user_id SET NOT NULL;
