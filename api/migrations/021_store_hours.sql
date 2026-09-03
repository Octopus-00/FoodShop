-- Lecture pédagogique — Horaires hebdomadaires habituels du magasin, avec jours de fermeture.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- Types entiers présents : SMALLINT (16 bits).
-- BOOLEAN représente une valeur logique TRUE/FALSE.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- TIME conserve une heure de la journée sans date ni fuseau horaire.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques.
-- La contrainte exige des horaires renseignés et croissants lorsque closed est FALSE.
-- Le jour fermé peut conserver des horaires : le CHECK ne les oblige pas à devenir NULL.

CREATE TABLE store_hours (
    id BIGSERIAL PRIMARY KEY,

    day_of_week SMALLINT NOT NULL,

    open_time TIME,

    close_time TIME,

    closed BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_store_hours_day
        UNIQUE (day_of_week),

    CONSTRAINT chk_store_hours_day
        CHECK (day_of_week BETWEEN 1 AND 7),

    CONSTRAINT chk_store_hours_times
        CHECK (
            closed = TRUE
            OR (
                open_time IS NOT NULL
                AND close_time IS NOT NULL
                AND close_time > open_time
            )
        )
);

