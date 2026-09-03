-- Lecture pédagogique — Paramètres du magasin : fuseau horaire et heure limite des commandes entreprises.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- TIME conserve une heure de la journée sans date ni fuseau horaire.
-- PRIMARY KEY crée un index unique.
-- Aucune contrainte ne limite cette table à une seule ligne de paramètres.

CREATE TABLE store_settings (
    id BIGSERIAL PRIMARY KEY,

    timezone VARCHAR(100) NOT NULL,

    company_order_cutoff TIME NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

