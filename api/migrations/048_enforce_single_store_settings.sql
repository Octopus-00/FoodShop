-- Lecture pédagogique — Garantit une configuration boutique unique pour FoodShop V1.
-- Dépendance : 019_store_settings.sql crée la table de paramètres.
-- Cette migration ne choisit, ne fusionne et ne supprime aucune configuration.
-- Elle garantit au maximum une ligne, sans rendre l'existence d'une ligne obligatoire.
-- ============================================================
-- FoodShop
-- Migration 048
-- Store Settings singleton
-- ============================================================


-- La garde s'exécute avant la création de l'index. Si plusieurs configurations
-- existent déjà, aucune ne peut être considérée comme autoritaire automatiquement :
-- le Migration Runner annule alors toute la migration et exige une résolution manuelle.
DO $$
BEGIN
    IF (SELECT COUNT(*) FROM store_settings) > 1 THEN
        RAISE EXCEPTION 'migration 048: multiple store_settings rows require manual resolution'
            USING ERRCODE = 'unique_violation';
    END IF;
END;
$$;

-- L'expression constante TRUE produit la même clé d'index pour chaque ligne.
-- UNIQUE autorise donc la première ligne, mais refuse toute deuxième ligne.
-- DELETE reste autorisé : PostgreSQL garantit au maximum une configuration,
-- et non la présence permanente d'une configuration.
CREATE UNIQUE INDEX uq_store_settings_singleton
    ON store_settings ((TRUE));
