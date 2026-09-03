-- Lecture pédagogique — Exceptions datées aux horaires habituels : fermeture ou horaires particuliers.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- TEXT stocke du texte sans limite de longueur déclarée dans la colonne.
-- BOOLEAN représente une valeur logique TRUE/FALSE.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- DATE conserve une date sans heure ; CURRENT_DATE désigne la date courante de la transaction.
-- TIME conserve une heure de la journée sans date ni fuseau horaire.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques.
-- UNIQUE(exception_date) limite à une exception par date.
-- Cette table complète store_hours (021) par convention métier, sans clé étrangère vers elle.

CREATE TABLE store_exceptions (
    id BIGSERIAL PRIMARY KEY,

    exception_date DATE NOT NULL UNIQUE,

    closed BOOLEAN NOT NULL DEFAULT TRUE,

    open_time TIME,

    close_time TIME,

    reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_store_exception_hours
        CHECK (
            closed = TRUE
            OR (
                open_time IS NOT NULL
                AND close_time IS NOT NULL
                AND close_time > open_time
            )
        )
);

