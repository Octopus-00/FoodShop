-- Lecture pédagogique — Types de contenants consignés et leur valeur unitaire en centimes.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- Types entiers présents : INTEGER (32 bits). Les *_cents stockent des montants en centimes.
-- BOOLEAN représente TRUE/FALSE ; active permet une désactivation logique sans suppression.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- CHECK refuse les lignes où sa condition est fausse ; NOT NULL traite séparément les valeurs absentes.
-- >= signifie supérieur ou égal, > strictement supérieur ; AND exige les conditions, OR accepte une alternative.
-- PRIMARY KEY et UNIQUE créent des index uniques.

CREATE TABLE crate_types (
    id BIGSERIAL PRIMARY KEY,

    name VARCHAR(100) NOT NULL UNIQUE,

    unit_value_cents INTEGER NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_crate_type_value
        CHECK (unit_value_cents >= 0)
);

