-- Lecture pédagogique — Registre technique des versions SQL déjà appliquées par le Runner Go.
-- Dépendances : aucune table ni aucun enum métier préalable.
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- PRIMARY KEY crée un index unique.
-- Le Runner de api/internal/migrations/runner.go consulte cette table avant chaque migration.
-- Attention à l’amorçage : sur une base vide, cette consultation précède la création prévue ici en 033.
-- La version correspond au nom du fichier sans .sql ; aucune empreinte du contenu n’est stockée.

-- version est la PRIMARY KEY : texte unique et obligatoire, sans identifiant numérique séparé.
CREATE TABLE schema_migrations (
    version VARCHAR(50) PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

