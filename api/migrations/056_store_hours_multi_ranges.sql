-- Lecture pédagogique — Une ligne représente désormais une plage pendant
-- laquelle le Shop Company est ouvert. Plusieurs plages peuvent appartenir au
-- même jour ; l'absence de ligne signifie que ce jour est entièrement fermé.
--
-- Cette migration transforme uniquement le modèle existant. Elle conserve les
-- anciennes plages ouvertes et retire les anciennes lignes sentinelles où
-- closed=TRUE. Les futurs horaires métier ne sont pas installés ici.
--
-- Le Migration Runner exécute tout ce fichier dans une transaction : une erreur
-- annule donc ensemble les suppressions de données et les changements de schéma.

-- Vérifier que les lignes ouvertes historiques possèdent bien les valeurs
-- attendues par le nouveau modèle avant de commencer la transformation.
-- Une anomalie provoque une exception et empêche toute migration partielle.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM store_hours
        WHERE closed = FALSE
          AND (
              open_time IS NULL
              OR close_time IS NULL
              OR open_time >= close_time
          )
    ) THEN
        RAISE EXCEPTION 'migration 056: incompatible open store hours require manual resolution'
            USING ERRCODE = 'check_violation';
    END IF;
END;
$$;

-- Dans l'ancien modèle, une ligne closed=TRUE représentait un jour fermé.
-- Dans le nouveau modèle, ce même état est représenté par l'absence de plage.
DELETE FROM store_hours
WHERE closed = TRUE;

-- L'ancien CHECK dépend de la colonne closed et doit disparaître avant elle.
ALTER TABLE store_hours
    DROP CONSTRAINT chk_store_hours_times;

-- Plusieurs plages doivent pouvoir porter le même numéro de jour.
ALTER TABLE store_hours
    DROP CONSTRAINT uq_store_hours_day;

-- Chaque ligne restante est une plage ouverte complète : ses deux bornes sont
-- obligatoires. TIME WITHOUT TIME ZONE conserve une heure civile indépendante
-- du fuseau global stocké dans store_settings.timezone.
ALTER TABLE store_hours
    ALTER COLUMN open_time SET NOT NULL,
    ALTER COLUMN close_time SET NOT NULL,
    DROP COLUMN closed;

-- Une plage reste dans une seule journée. PostgreSQL TIME accepte 24:00 comme
-- borne de fin : 18:30–24:00 est donc valide, tandis que 18:00–02:00 et une
-- plage vide sont refusées par open_time < close_time.
ALTER TABLE store_hours
    ADD CONSTRAINT chk_store_hours_range
        CHECK (open_time < close_time);

-- La contrainte d'exclusion garantit l'invariant même lorsque deux transactions
-- écrivent simultanément. Elle utilise uniquement le type range GiST natif de
-- PostgreSQL et ne nécessite aucune extension.
--
-- Chaque heure devient un nombre exact de microsecondes. Le jour est placé dans
-- un espace numérique distinct grâce au pas de 100000000000, supérieur aux
-- 86400000000 microsecondes d'une journée. Deux jours différents ne peuvent
-- donc jamais entrer en conflit, y compris autour de minuit.
--
-- Les bornes '[]' sont intentionnelles pour cette règle de configuration :
-- elles font entrer en conflit les chevauchements mais aussi les plages qui se
-- touchent. Les horaires réels conservent la sémantique [open_time, close_time),
-- tandis que la configuration canonique refuse 12:00–15:00 suivi de 15:00–18:00
-- et demande de stocker une seule plage 12:00–18:00.
ALTER TABLE store_hours
    ADD CONSTRAINT ex_store_hours_no_overlap_or_adjacency
        EXCLUDE USING gist (
            int8range(
                day_of_week::BIGINT * 100000000000
                    + (EXTRACT(EPOCH FROM open_time) * 1000000)::BIGINT,
                day_of_week::BIGINT * 100000000000
                    + (EXTRACT(EPOCH FROM close_time) * 1000000)::BIGINT,
                '[]'
            ) WITH &&
        );
