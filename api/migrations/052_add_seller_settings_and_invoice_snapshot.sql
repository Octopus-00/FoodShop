-- FoodShop conserve séparément la configuration vendeur modifiable et les
-- données historiques copiées dans chaque future facture.

-- Une clé primaire constante matérialise le singleton sans mélanger ces données
-- légales avec store_settings, réservé au fuseau et aux règles de livraison.
CREATE TABLE seller_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    legal_name VARCHAR(255) NOT NULL,
    address VARCHAR(255) NOT NULL,
    postal_code VARCHAR(20) NOT NULL,
    locality VARCHAR(100) NOT NULL,
    country VARCHAR(100) NOT NULL,
    uid VARCHAR(50),
    vat_number VARCHAR(50),
    email VARCHAR(255) NOT NULL,
    phone VARCHAR(50) NOT NULL,
    -- Clé portable sous STORAGE_ROOT, jamais un chemin absolu.
    logo_path TEXT,
    -- Empreinte binaire SHA-256 du fichier référencé.
    logo_sha256 BYTEA,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_seller_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_seller_settings_required_text CHECK (
        legal_name = BTRIM(legal_name) AND legal_name <> '' AND
        address = BTRIM(address) AND address <> '' AND
        postal_code = BTRIM(postal_code) AND postal_code <> '' AND
        locality = BTRIM(locality) AND locality <> '' AND
        country = BTRIM(country) AND country <> '' AND
        email = BTRIM(email) AND email <> '' AND
        phone = BTRIM(phone) AND phone <> ''
    ),
    CONSTRAINT chk_seller_settings_optional_text CHECK (
        (uid IS NULL OR (uid = BTRIM(uid) AND uid <> '')) AND
        (vat_number IS NULL OR (vat_number = BTRIM(vat_number) AND vat_number <> ''))
    ),
    CONSTRAINT chk_seller_settings_logo_pair CHECK (
        (logo_path IS NULL AND logo_sha256 IS NULL) OR
        (logo_path IS NOT NULL AND logo_path = BTRIM(logo_path) AND logo_path <> ''
         AND OCTET_LENGTH(logo_sha256) = 32)
    )
);

-- Initialisation métier exacte ; IDE, numéro TVA et logo restent inconnus.
INSERT INTO seller_settings (
    legal_name, address, postal_code, locality, country,
    uid, vat_number, email, phone, logo_path, logo_sha256
) VALUES (
    'FOODSHOP SARL', 'Place de l’ancien-port 4', '1800', 'Vevey', 'Suisse',
    NULL, NULL, 'info@foodshop.ch', '021 345 67 89', NULL, NULL
);

-- La base locale validée ne contient aucune facture. Sur une base contenant
-- déjà un historique, la migration refuse d'inventer rétroactivement le vendeur.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices) THEN
        RAISE EXCEPTION 'migration 052: existing invoices require manual seller snapshot backfill';
    END IF;
END;
$$;

ALTER TABLE invoices
    ADD COLUMN seller_legal_name VARCHAR(255) NOT NULL,
    ADD COLUMN seller_address VARCHAR(255) NOT NULL,
    ADD COLUMN seller_postal_code VARCHAR(20) NOT NULL,
    ADD COLUMN seller_locality VARCHAR(100) NOT NULL,
    ADD COLUMN seller_country VARCHAR(100) NOT NULL,
    ADD COLUMN seller_uid VARCHAR(50),
    ADD COLUMN seller_vat_number VARCHAR(50),
    ADD COLUMN seller_email VARCHAR(255) NOT NULL,
    ADD COLUMN seller_phone VARCHAR(50) NOT NULL,
    -- Chaque facture copiera la clé et l'empreinte du fichier exact au moment
    -- de son émission. Un remplacement des Settings crée toujours une autre clé.
    ADD COLUMN seller_logo_path TEXT,
    ADD COLUMN seller_logo_sha256 BYTEA,
    ADD CONSTRAINT chk_invoice_seller_required_text CHECK (
        seller_legal_name = BTRIM(seller_legal_name) AND seller_legal_name <> '' AND
        seller_address = BTRIM(seller_address) AND seller_address <> '' AND
        seller_postal_code = BTRIM(seller_postal_code) AND seller_postal_code <> '' AND
        seller_locality = BTRIM(seller_locality) AND seller_locality <> '' AND
        seller_country = BTRIM(seller_country) AND seller_country <> '' AND
        seller_email = BTRIM(seller_email) AND seller_email <> '' AND
        seller_phone = BTRIM(seller_phone) AND seller_phone <> ''
    ),
    ADD CONSTRAINT chk_invoice_seller_logo_pair CHECK (
        (seller_logo_path IS NULL AND seller_logo_sha256 IS NULL) OR
        (seller_logo_path IS NOT NULL AND seller_logo_path = BTRIM(seller_logo_path)
         AND seller_logo_path <> '' AND OCTET_LENGTH(seller_logo_sha256) = 32)
    );
