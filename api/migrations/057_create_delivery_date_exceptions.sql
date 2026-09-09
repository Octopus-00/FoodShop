-- Lecture pédagogique — Cette table décrit uniquement les exceptions datées
-- du calendrier de LIVRAISON Company. Elle ne représente ni les horaires du
-- Shop Company, ni ses plages d'ouverture, qui restent des concepts séparés.
--
-- La migration crée le futur modèle explicite sans encore modifier Checkout.
-- Le code actuel continue temporairement à lire store_exceptions : cette
-- ancienne table doit donc rester présente jusqu'à la future bascule atomique
-- du consumer. Il n'existe ainsi qu'une seule autorité active pendant B0.

-- Aucun backfill implicite n'est sûr : l'ancien booléen closed et les anciennes
-- heures ne suffisent pas à déterminer une décision available sans ambiguïté.
-- La garde arrête toute la migration si une donnée ancienne apparaît. Le
-- Migration Runner exécute ce fichier dans une transaction, donc une exception
-- empêche également la création de la nouvelle table.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM store_exceptions) THEN
        RAISE EXCEPTION 'migration 057: store exceptions require manual resolution'
            USING ERRCODE = 'check_violation';
    END IF;
END;
$$;

-- CREATE TABLE introduit la future ressource globale. Une ligne porte une
-- décision pour une date civile, interprétée ultérieurement dans le fuseau de
-- store_settings.timezone :
--
-- available = FALSE : cette date ne peut pas être utilisée pour une livraison.
-- available = TRUE  : cette date peut être utilisée même si son jour de semaine
--                     est inactif dans delivery_days.
--
-- BIGSERIAL fournit un identifiant technique 64 bits. PRIMARY KEY interdit les
-- valeurs NULL et les doublons d'identifiant. DATE conserve une date civile
-- sans lui attacher de fuseau horaire. BOOLEAN exprime exactement la décision
-- disponible/indisponible, sans enum supplémentaire.
CREATE TABLE delivery_date_exceptions (
    id BIGSERIAL PRIMARY KEY,

    exception_date DATE NOT NULL,

    available BOOLEAN NOT NULL,

    reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Une date possède une seule décision de livraison globale. Cette
    -- contrainte crée aussi l'index B-tree nécessaire aux recherches par date ;
    -- aucun index supplémentaire n'est justifié dans le modèle actuel.
    CONSTRAINT uq_delivery_date_exceptions_date
        UNIQUE (exception_date)
);

-- B0 n'ajoute volontairement aucun trigger de version : l'administration et
-- son verrouillage optimiste seront conçus dans une étape distincte.
