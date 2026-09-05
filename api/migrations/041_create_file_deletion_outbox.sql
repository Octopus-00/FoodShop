-- Migration 041 : crée une file transactionnelle pour les suppressions de fichiers.
-- PostgreSQL et le filesystem ne partagent pas une transaction atomique : le code
-- métier pourra donc enregistrer durablement une tâche dans la même transaction
-- que la suppression d'une ligne, puis un worker traitera le fichier après COMMIT.

-- La table est générique afin de servir plus tard à d'autres fichiers que les images
-- de produits. Elle ne possède aucune FK vers products : une tâche doit rester
-- autonome après la suppression du produit qui l'a provoquée.
CREATE TABLE file_deletion_outbox (
    id BIGSERIAL PRIMARY KEY,

    -- storage_key est une clé portable comme products/123/image.webp, jamais un
    -- chemin absolu propre à une machine. Le code Go résoudra cette clé vers le
    -- stockage réel et vérifiera le fichier, son extension ou son type MIME.
    storage_key TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- NULL signifie que la tâche attend encore son traitement. Une date indique
    -- que le worker a considéré la suppression comme terminée.
    processed_at TIMESTAMPTZ,

    attempt_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,

    CONSTRAINT chk_file_deletion_outbox_storage_key
        CHECK (storage_key = BTRIM(storage_key) AND storage_key <> ''),

    CONSTRAINT chk_file_deletion_outbox_attempt_count
        CHECK (attempt_count >= 0)
);

-- Cet index partiel contient seulement les tâches encore en attente. Son ordre
-- permet au futur worker de sélectionner les tâches arrivées à échéance par
-- next_attempt_at, puis par id. Le worker restera hors de la transaction métier
-- et pourra reprogrammer une tentative si la suppression physique échoue.
CREATE INDEX idx_file_deletion_outbox_pending
    ON file_deletion_outbox (next_attempt_at, id)
    WHERE processed_at IS NULL;

-- storage_key n'est volontairement pas UNIQUE : l'Outbox représente des événements
-- et une nouvelle demande portant sur la même clé peut être enregistrée plus tard.
-- Une image produit par défaut n'est jamais inscrite ici : products.image_path NULL
-- signifie qu'aucune image personnalisée ne doit être supprimée.
