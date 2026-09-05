-- Migration 039 : renforce l'intégrité des champs métier de products.
-- Les contraintes refusent les données incompatibles au lieu de les corriger
-- silencieusement. Le Migration Runner exécute l'ensemble dans une transaction.

-- La casse saisie de la référence est conservée, mais les espaces périphériques
-- et la chaîne vide sont interdits. BTRIM applique la convention déjà utilisée
-- par les catégories et sous-catégories du projet.
ALTER TABLE products
    ADD CONSTRAINT chk_product_reference_normalized
        CHECK (reference = BTRIM(reference) AND reference <> ''),
    ADD CONSTRAINT chk_product_name_normalized
        CHECK (name = BTRIM(name) AND name <> ''),
    ADD CONSTRAINT chk_product_detail_normalized
        CHECK (detail IS NULL OR (detail = BTRIM(detail) AND detail <> '')),
    ADD CONSTRAINT chk_product_origin_normalized
        CHECK (origin IS NULL OR (origin = BTRIM(origin) AND origin <> '')),
    ADD CONSTRAINT chk_product_image_path_normalized
        CHECK (image_path IS NULL OR (image_path = BTRIM(image_path) AND image_path <> ''));

-- L'ancienne unicité comparait les références en tenant compte de la casse.
-- L'index fonctionnel interdit désormais, par exemple, REF-001 et ref-001,
-- tout en conservant dans la colonne la casse réellement saisie.
ALTER TABLE products
    DROP CONSTRAINT products_reference_key;

CREATE UNIQUE INDEX products_reference_ci_uidx
    ON products (LOWER(reference));

-- Une référence identifie durablement un produit et ne peut pas changer après
-- sa création. IS DISTINCT FROM exprime une comparaison sûre, même si les
-- colonnes devenaient un jour nullables. Le SQLSTATE 23514 correspond à une
-- violation de contrainte CHECK et le nom logique identifie précisément la règle.
CREATE FUNCTION prevent_product_reference_update()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.reference IS DISTINCT FROM OLD.reference THEN
        RAISE EXCEPTION 'product_reference_immutable'
            USING ERRCODE = '23514',
                  CONSTRAINT = 'product_reference_immutable';
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_products_reference_immutable
BEFORE UPDATE OF reference ON products
FOR EACH ROW
EXECUTE FUNCTION prevent_product_reference_update();

-- Un produit vendu doit avoir un prix strictement positif. Le stock minimum
-- conserve séparément sa règle existante, qui autorise zéro.
ALTER TABLE products
    DROP CONSTRAINT chk_product_price,
    ADD CONSTRAINT chk_product_price
        CHECK (price_cents > 0),
    DROP CONSTRAINT chk_product_weight,
    ADD CONSTRAINT chk_product_weight
        CHECK (weight_kg IS NULL OR weight_kg > 0),
    ADD CONSTRAINT chk_product_unit_quantity
        CHECK (unit_quantity IS NULL OR unit_quantity > 0),
    ADD CONSTRAINT chk_product_unit_content_value
        CHECK (unit_content_value IS NULL OR unit_content_value > 0),
    ADD CONSTRAINT chk_product_unit_content_pair
        CHECK ((unit_content_value IS NULL) = (unit_content_unit IS NULL));

-- unit_quantity reste indépendante du couple unit_content_value/unit_content_unit :
-- un colis peut seulement indiquer son nombre d'unités, et une pièce peut seulement
-- indiquer son contenu. image_path peut rester NULL même pour un produit actif ;
-- le futur code Go utilisera alors l'image produit par défaut.
