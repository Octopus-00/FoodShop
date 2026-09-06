-- Lecture pédagogique — Prépare les garanties structurelles nécessaires à Orders/Checkout.
-- Dépendances : orders (012), order_items (013), order_events (014), invoices (016),
-- invoice_items (017) et company_employee_permissions (005).
-- Cette migration n'ajoute aucun montant et ne développe aucune génération côté Go.
-- ============================================================
-- FoodShop
-- Migration 045
-- Idempotence, formats, unicité des lignes et index Orders
-- ============================================================


-- Ces deux colonnes mémorisent la clé fournie par le client et l'empreinte SHA-256
-- de la requête. BYTEA conserve directement les 32 octets du hash, sans texte hexadécimal.
-- Elles restent physiquement nullables pour ne pas réécrire les commandes historiques.
ALTER TABLE orders
    ADD COLUMN idempotency_key VARCHAR(128),
    ADD COLUMN idempotency_request_hash BYTEA;

-- NOT VALID évite de contrôler rétroactivement les lignes déjà présentes au moment
-- de la migration. PostgreSQL applique néanmoins ces CHECK aux nouveaux INSERT et
-- aux lignes touchées par un UPDATE après leur création.
ALTER TABLE orders
    ADD CONSTRAINT chk_orders_idempotency_required
        CHECK (
            idempotency_key IS NOT NULL
            AND idempotency_request_hash IS NOT NULL
        ) NOT VALID,
    ADD CONSTRAINT chk_orders_idempotency_key_format
        CHECK (
            idempotency_key <> ''
            AND idempotency_key = BTRIM(idempotency_key)
        ) NOT VALID,
    ADD CONSTRAINT chk_orders_idempotency_hash_length
        CHECK (OCTET_LENGTH(idempotency_request_hash) = 32) NOT VALID,
    -- Un même propriétaire ne peut employer une clé qu'une seule fois.
    -- Une autre valeur customer_user_id constitue un espace d'idempotence distinct.
    ADD CONSTRAINT uq_orders_customer_idempotency_key
        UNIQUE (customer_user_id, idempotency_key);

-- Le numéro reste généré par le futur code Go. Cette expression régulière impose :
-- préfixe FS, date sur huit chiffres, puis six lettres majuscules ou chiffres.
-- NOT VALID préserve d'éventuels numéros historiques d'un autre format.
ALTER TABLE orders
    ADD CONSTRAINT chk_orders_order_number_format
        CHECK (order_number ~ '^FS-[0-9]{8}-[A-Z0-9]{6}$') NOT VALID;

-- La facture suit le même principe avec le préfixe INV.
ALTER TABLE invoices
    ADD CONSTRAINT chk_invoices_invoice_number_format
        CHECK (invoice_number ~ '^INV-[0-9]{8}-[A-Z0-9]{6}$') NOT VALID;

-- Une commande ne peut contenir qu'une ligne par Product encore référencé.
-- PostgreSQL considère les NULL comme distincts dans une contrainte UNIQUE :
-- plusieurs lignes historiques devenues orphelines restent donc autorisées.
ALTER TABLE order_items
    ADD CONSTRAINT uq_order_items_order_product
        UNIQUE (order_id, product_id);

-- Consultation chronologique des commandes appartenant à un client.
CREATE INDEX idx_orders_customer_created
    ON orders (customer_user_id, created_at DESC, id DESC);

-- Consultation chronologique d'une entreprise. L'index partiel exclut les
-- commandes individuelles, dont company_id vaut NULL.
CREATE INDEX idx_orders_company_created
    ON orders (company_id, created_at DESC, id DESC)
    WHERE company_id IS NOT NULL;

-- Consultation chronologique des commandes réellement créées par un User,
-- notamment un employé agissant pour une entreprise.
CREATE INDEX idx_orders_created_by_created
    ON orders (created_by_user_id, created_at DESC, id DESC);

-- File de travail Admin des commandes encore PENDING.
CREATE INDEX idx_orders_pending_created
    ON orders (created_at, id)
    WHERE status = 'PENDING';

-- Ces index commencent par leur clé étrangère afin d'accélérer le chargement
-- ordonné des lignes, événements et lignes de facture d'un parent donné.
CREATE INDEX idx_order_items_order_id_id
    ON order_items (order_id, id);

CREATE INDEX idx_order_events_order_created_id
    ON order_events (order_id, created_at, id);

CREATE INDEX idx_invoice_items_invoice_id_id
    ON invoice_items (invoice_id, id);

-- L'unique existant uq_company_employee commence par company_id. Cet index inverse
-- l'ordre pour résoudre rapidement les entreprises actives d'un employé donné ;
-- sa clause WHERE limite sa taille aux associations utilisables par Checkout.
CREATE INDEX idx_company_employee_active_employee_company
    ON company_employee_permissions (employee_user_id, company_id)
    WHERE active = TRUE;
