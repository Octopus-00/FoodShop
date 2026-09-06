-- Lecture pédagogique — Compte client principal d'une entreprise.
-- Dépendances : 003_users.sql (users et ses enums) et 004_companies.sql (companies).
-- Cette migration est progressive : une entreprise historique peut temporairement
-- conserver main_account_user_id à NULL jusqu'au backfill contrôlé de la migration 044.
-- Aucun compte n'est déduit automatiquement d'un nom, d'un email ou d'une autre donnée.
-- ============================================================
-- FoodShop
-- Migration 043
-- Compte principal des entreprises
-- ============================================================


-- ADD COLUMN ajoute le lien sans imposer encore NOT NULL.
-- BIGINT correspond au type de users.id.
ALTER TABLE companies
    ADD COLUMN main_account_user_id BIGINT;

-- La FOREIGN KEY exige qu'une valeur non NULL désigne un utilisateur existant.
-- ON DELETE RESTRICT interdit de supprimer un compte encore référencé par une entreprise.
-- UNIQUE garantit qu'un même utilisateur ne peut être le compte principal que d'une entreprise.
ALTER TABLE companies
    ADD CONSTRAINT fk_companies_main_account_user
        FOREIGN KEY (main_account_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT uq_companies_main_account_user
        UNIQUE (main_account_user_id);

-- Une clé étrangère ne peut pas vérifier les autres colonnes de users.
-- Cette fonction trigger contrôle donc le rôle, le type client et l'état actif
-- au moment où un compte principal non NULL est affecté à une entreprise.
CREATE FUNCTION validate_company_main_account_user()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    account_role user_role;
    account_customer_type customer_type;
    account_active BOOLEAN;
BEGIN
    -- Une mise à jour sans changement du lien ne constitue pas une nouvelle affectation.
    -- Elle reste notamment possible pour une entreprise historique dont le lien vaut NULL.
    IF TG_OP = 'UPDATE'
       AND NEW.main_account_user_id IS NOT DISTINCT FROM OLD.main_account_user_id THEN
        RETURN NEW;
    END IF;

    -- NULL reste temporairement autorisé par 043 ; le futur 044 finalisera NOT NULL.
    IF NEW.main_account_user_id IS NULL THEN
        RETURN NEW;
    END IF;

    -- FOR UPDATE verrouille la ligne User jusqu'à la fin de la transaction.
    -- Un changement concurrent de rôle ou de customer_type ne peut ainsi pas
    -- contourner le contrôle réciproque installé plus bas.
    SELECT role, customer_type, active
    INTO account_role, account_customer_type, account_active
    FROM users
    WHERE id = NEW.main_account_user_id
    FOR UPDATE;

    -- La FK rejetterait aussi cet identifiant ; cette erreur explicite garde
    -- toutefois la validation du trigger complète et compréhensible.
    IF NOT FOUND THEN
        RAISE EXCEPTION 'main account user % does not exist', NEW.main_account_user_id
            USING ERRCODE = 'foreign_key_violation';
    END IF;

    IF account_role <> 'USER'
       OR account_customer_type <> 'COMPANY'
       OR NOT account_active THEN
        RAISE EXCEPTION 'main account user must be an active USER with customer type COMPANY'
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NEW;
END;
$$;

-- BEFORE exécute la validation avant l'écriture de la ligne Company.
-- INSERT couvre une nouvelle entreprise ; UPDATE couvre une nouvelle affectation.
CREATE TRIGGER trg_validate_company_main_account_user
    BEFORE INSERT OR UPDATE ON companies
    FOR EACH ROW
    EXECUTE FUNCTION validate_company_main_account_user();

-- Cette seconde fonction protège la relation dans le sens inverse.
-- Un User déjà référencé peut être désactivé, mais ne peut plus devenir EMPLOYEE,
-- ADMIN ou INDIVIDUAL tant qu'il reste le compte principal d'une entreprise.
CREATE FUNCTION protect_company_main_account_user_classification()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF (NEW.role <> 'USER' OR NEW.customer_type <> 'COMPANY')
       AND EXISTS (
           SELECT 1
           FROM companies
           WHERE main_account_user_id = OLD.id
       ) THEN
        RAISE EXCEPTION 'a company main account must remain USER with customer type COMPANY'
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NEW;
END;
$$;

-- UPDATE OF limite ce trigger aux deux colonnes dont la modification pourrait
-- rendre un compte principal incompatible. La colonne active est volontairement exclue.
CREATE TRIGGER trg_protect_company_main_account_user_classification
    BEFORE UPDATE OF role, customer_type ON users
    FOR EACH ROW
    EXECUTE FUNCTION protect_company_main_account_user_classification();
