-- Migration 042 : renforce la table product_promotions existante pour la V1.
-- Aucune donnée n'est corrigée : les CHECK, UNIQUE et la garde explicite font
-- échouer transactionnellement la migration si l'état existant est incompatible.

-- Une seule configuration promotionnelle peut exister par produit. La contrainte
-- crée aussi l'unique index nécessaire aux recherches par product_id.
ALTER TABLE product_promotions
    ADD CONSTRAINT uq_product_promotions_product_id
        UNIQUE (product_id);

-- Les anciennes règles autorisaient un prix nul et des bornes identiques.
-- V1 exige un prix strictement positif et une période de durée positive lorsque
-- ses deux bornes existent ; chaque borne reste facultative indépendamment.
ALTER TABLE product_promotions
    DROP CONSTRAINT chk_promotion_price,
    ADD CONSTRAINT chk_product_promotions_price_positive
        CHECK (promotional_price_cents > 0),
    DROP CONSTRAINT chk_promotion_dates,
    ADD CONSTRAINT chk_product_promotions_dates_order
        CHECK (
            starts_at IS NULL
            OR ends_at IS NULL
            OR ends_at > starts_at
        );

-- Un CHECK ne peut pas comparer durablement deux tables. Cette garde valide les
-- lignes antérieures avant que les triggers protègent toutes les écritures futures.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM product_promotions AS promotion
        JOIN products AS product ON product.id = promotion.product_id
        WHERE promotion.promotional_price_cents >= product.price_cents
    ) THEN
        RAISE EXCEPTION
            USING ERRCODE = '23514',
                  CONSTRAINT = 'chk_product_promotion_below_product_price',
                  MESSAGE = 'product promotion price must be below product price';
    END IF;
END
$$;

-- Une écriture Promotion verrouille d'abord son Product. Le prix lu ne peut donc
-- pas changer avant la fin de la transaction. Si le produit est absent, la
-- FOREIGN KEY existante conserve l'autorité et produira son erreur habituelle.
CREATE FUNCTION enforce_promotion_price_below_product_price()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    normal_price_cents INTEGER;
BEGIN
    SELECT price_cents
    INTO normal_price_cents
    FROM products
    WHERE id = NEW.product_id
    FOR UPDATE;

    IF FOUND AND NEW.promotional_price_cents >= normal_price_cents THEN
        RAISE EXCEPTION
            USING ERRCODE = '23514',
                  CONSTRAINT = 'chk_product_promotion_below_product_price',
                  MESSAGE = 'product promotion price must be below product price';
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_product_promotions_price_below_product_price
BEFORE INSERT OR UPDATE OF product_id, promotional_price_cents
ON product_promotions
FOR EACH ROW
EXECUTE FUNCTION enforce_promotion_price_below_product_price();

-- UPDATE verrouille déjà la ligne Product avant ce trigger. La lecture de la
-- promotion suit donc l'ordre commun Product puis Promotion. Une baisse du prix
-- normal incompatible est refusée, sans modifier ni désactiver la promotion.
CREATE FUNCTION enforce_product_price_above_promotion()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    promotion_price_cents INTEGER;
BEGIN
    SELECT promotional_price_cents
    INTO promotion_price_cents
    FROM product_promotions
    WHERE product_id = NEW.id;

    IF FOUND AND promotion_price_cents >= NEW.price_cents THEN
        RAISE EXCEPTION
            USING ERRCODE = '23514',
                  CONSTRAINT = 'chk_product_promotion_below_product_price',
                  MESSAGE = 'product promotion price must be below product price';
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_products_price_above_promotion
BEFORE UPDATE OF price_cents
ON products
FOR EACH ROW
WHEN (OLD.price_cents IS DISTINCT FROM NEW.price_cents)
EXECUTE FUNCTION enforce_product_price_above_promotion();
