-- ============================================================
-- FoodShop
-- Migration 034 : sessions serveur authentifiées et révocables
-- ============================================================
-- Dépend de users, créée par 003_users.sql après les enums de 002_types.sql.
-- Le Runner suit cette migration via schema_migrations, créée par 033.
-- Cette table ne contient pas de pré-session anonyme : user_id est obligatoire.
-- La protection CSRF avant connexion sera conçue séparément.
--
-- CREATE TABLE nom (...) crée une table ; chaque colonne se lit : nom, type,
-- puis contraintes. Les virgules séparent les éléments ; ; termine la commande.
-- NOT NULL impose une valeur ; NULL représente une valeur absente.
CREATE TABLE sessions (
    -- Empreinte SHA-256 du token aléatoire, jamais le token original du cookie.
    -- BYTEA stocke des octets : SHA-256 produit 32 octets (pas 64 caractères hex).
    -- La base vérifie la taille, mais ne peut pas prouver que le token a été haché.
    -- Le futur code Go devra calculer l'empreinte avant toute écriture.
    -- PRIMARY KEY impose unicité et absence de NULL, et crée un index unique.
    -- Aucun id supplémentaire ni contrainte UNIQUE redondante n'est nécessaire.
    token_hash BYTEA PRIMARY KEY,

    -- BIGINT correspond au type de users.id ; plusieurs sessions peuvent
    -- appartenir au même utilisateur, donc cette colonne n'est pas UNIQUE.
    user_id BIGINT NOT NULL,

    -- Empreinte SHA-256 du jeton CSRF associé à la session authentifiée.
    -- Le mécanisme qui créera et vérifiera ce jeton sera implémenté plus tard.
    csrf_token_hash BYTEA NOT NULL,

    -- TIMESTAMPTZ représente un instant, affiché selon le fuseau de la session SQL.
    -- DEFAULT NOW() initialise la date au début de la transaction d'insertion.
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Dernière activité retenue par le serveur ; initialisée comme created_at.
    -- DEFAULT ne met pas cette colonne à jour lors des requêtes suivantes.
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Échéance absolue obligatoire, fournie par le futur service de sessions.
    -- Aucune durée métier n'est figée dans cette migration.
    expires_at TIMESTAMPTZ NOT NULL,

    -- NULL signifie « pas explicitement révoquée », pas « encore valide ».
    -- Une session peut expirer naturellement sans avoir de revoked_at.
    revoked_at TIMESTAMPTZ,

    -- FOREIGN KEY désigne la colonne locale ; REFERENCES exige un users.id existant.
    -- ON DELETE CASCADE supprime les sessions si l'utilisateur est supprimé.
    -- Désactiver users.active ne supprime rien : l'API devra aussi vérifier ce champ.
    CONSTRAINT fk_session_user
        FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON DELETE CASCADE,

    -- CHECK refuse une ligne si la condition est fausse.
    -- octet_length mesure le nombre d'octets, indépendamment de leur affichage.
    CONSTRAINT chk_session_token_hash_length
        CHECK (octet_length(token_hash) = 32),

    CONSTRAINT chk_session_csrf_token_hash_length
        CHECK (octet_length(csrf_token_hash) = 32),

    -- La session doit disposer d'une période de validité non vide.
    CONSTRAINT chk_session_expiration
        CHECK (expires_at > created_at),

    -- L'activité ne peut précéder la création ni atteindre/dépasser l'échéance.
    -- AND exige les deux conditions ; >= inclut l'égalité, < l'exclut.
    CONSTRAINT chk_session_last_seen
        CHECK (last_seen_at >= created_at AND last_seen_at < expires_at),

    -- IS NULL accepte l'absence de révocation ; OR accepte l'autre condition.
    -- Une révocation après expiration reste possible, notamment pour un logout tardif.
    CONSTRAINT chk_session_revocation
        CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

-- CREATE INDEX nom ON table (colonne) crée un index B-tree par défaut.
-- Contrairement à UNIQUE, ces index autorisent plusieurs valeurs identiques.
-- PostgreSQL n'indexe pas automatiquement le côté enfant d'une clé étrangère.
-- Cet index facilite la recherche et la révocation des sessions d'un utilisateur.
CREATE INDEX idx_sessions_user_id ON sessions (user_id);

-- Cet index facilite la recherche des échéances pour le nettoyage futur.
-- Il ne supprime aucune ligne et ne déclenche aucune expiration automatiquement.
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

-- Les CHECK vérifient la cohérence des données, pas l'écoulement du temps.
-- À chaque accès, l'API devra vérifier révocation, échéance, délai d'inactivité
-- à partir de last_seen_at, et statut actif de l'utilisateur.
