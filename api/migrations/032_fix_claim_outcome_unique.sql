-- Lecture pédagogique — limiter chaque réclamation à une seule suite enregistrée.
-- Dépend de 025_claim_outcomes.sql, qui crée claim_outcomes et son lien vers claims (024).
-- ALTER TABLE modifie la table ; ADD CONSTRAINT nomme une nouvelle règle.
-- UNIQUE(claim_id) interdit deux lignes pour une même réclamation et crée un index unique.
-- claim_id est déjà NOT NULL ; il ne peut donc pas contourner cette règle par une valeur absente.
-- Si des doublons existent déjà, l’ajout échoue ; cette migration ne les supprime pas.

ALTER TABLE claim_outcomes
ADD CONSTRAINT uq_claim_outcome_claim
UNIQUE (claim_id);

