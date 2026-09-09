-- Lecture pédagogique — La migration 057 a introduit
-- delivery_date_exceptions, puis Checkout a été basculé vers cette nouvelle
-- autorité. store_exceptions est désormais une table historique sans consumer.
--
-- Le Migration Runner exécute chaque fichier dans une transaction. Toute
-- exception levée par la garde annule donc la migration entière et empêche son
-- enregistrement dans schema_migrations.
DO $$
BEGIN
    -- to_regclass retourne NULL si la relation nommée n'existe pas. Cette garde
    -- refuse un schéma inattendu au lieu de le masquer avec DROP TABLE IF EXISTS.
    IF to_regclass('public.store_exceptions') IS NULL THEN
        RAISE EXCEPTION 'migration 058: legacy store_exceptions table is missing'
            USING ERRCODE = 'undefined_table';
    END IF;

    -- Aucun mapping automatique n'est suffisamment sûr entre l'ancien modèle
    -- et delivery_date_exceptions. La présence d'une seule ligne exige donc une
    -- résolution manuelle avant de pouvoir supprimer la table.
    IF EXISTS (SELECT 1 FROM store_exceptions) THEN
        RAISE EXCEPTION 'migration 058: store exceptions require manual resolution'
            USING ERRCODE = 'check_violation';
    END IF;
END;
$$;

-- DROP TABLE supprime définitivement la table vide, ses contraintes, ses index
-- implicites et sa séquence BIGSERIAL. Aucun autre objet métier n'est modifié.
DROP TABLE store_exceptions;
