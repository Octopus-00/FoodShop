-- Lecture pédagogique — En-têtes de commande : client, entreprise éventuelle, états et adresse de livraison.
-- Dépendances : 002_types.sql (enums : order_status, payment_mode, payment_status); 003_users.sql (users); 004_companies.sql (companies).
-- CREATE TABLE crée la table ; lire chaque colonne comme nom, type, puis contraintes.
-- Les virgules séparent les définitions ; le point-virgule termine la commande.
-- NOT NULL interdit NULL (valeur manquante) ; une PRIMARY KEY l’interdit aussi implicitement.
-- DEFAULT fournit une valeur si la colonne est omise à l’insertion ; ce n’est pas un recalcul permanent.
-- BIGSERIAL fournit un entier 64 bits avec séquence ; PRIMARY KEY identifie chaque ligne sans NULL ni doublon.
-- VARCHAR(n) borne la longueur du texte à n caractères ; les apostrophes délimitent les valeurs textuelles.
-- Types entiers présents : BIGINT (64 bits).
-- TIMESTAMPTZ représente un instant affiché selon le fuseau de session ; NOW() prend l’instant de début de transaction.
-- updated_at reçoit une valeur initiale, mais aucun trigger ne le rafraîchit lors des UPDATE dans ce fichier.
-- DATE conserve une date sans heure ; CURRENT_DATE désigne la date courante de la transaction.
-- CONSTRAINT donne un nom à une règle afin de l’identifier dans les erreurs ou un ALTER TABLE.
-- FOREIGN KEY désigne les colonnes locales ; REFERENCES impose une ligne parent existante pour les valeurs non NULL.
-- UNIQUE interdit les doublons de valeur ou de combinaison ; les NULL restent distincts par défaut.
-- PRIMARY KEY et UNIQUE créent des index uniques. Les clés étrangères ne créent pas automatiquement d’index côté enfant.
-- Les coordonnées client et de livraison conservent les informations propres à la commande.
-- Les enums limitent les valeurs possibles, sans imposer les transitions entre états.

CREATE TABLE orders (
    id BIGSERIAL PRIMARY KEY,

    order_number VARCHAR(50) NOT NULL UNIQUE,

    customer_user_id BIGINT NOT NULL,

    company_id BIGINT,

    created_by_user_id BIGINT NOT NULL,

    status order_status NOT NULL DEFAULT 'PENDING',

    payment_mode payment_mode NOT NULL,

    payment_status payment_status NOT NULL DEFAULT 'PENDING',

    planned_delivery_date DATE NOT NULL,

    customer_number VARCHAR(50),
    customer_name VARCHAR(255),
    customer_email VARCHAR(255),
    customer_phone VARCHAR(50),

    delivery_address VARCHAR(255) NOT NULL,
    delivery_postal_code VARCHAR(20) NOT NULL,
    delivery_locality VARCHAR(100) NOT NULL,
    delivery_country VARCHAR(100) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Lien customer_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_order_customer
        FOREIGN KEY (customer_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT,

    -- Lien company_id -> companies.id ; le parent vient de 004_companies.sql.
    -- ON DELETE SET NULL conserve ces lignes et efface leur référence en la mettant à NULL.
    CONSTRAINT fk_order_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id)
        ON DELETE SET NULL,

    -- Lien created_by_user_id -> users.id ; le parent vient de 003_users.sql.
    -- ON DELETE RESTRICT refuse de supprimer le parent tant que ces lignes le référencent.
    CONSTRAINT fk_order_created_by
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE RESTRICT
);

