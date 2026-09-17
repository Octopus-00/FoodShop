-- Promotion standard: minimum_quantity IS NULL.
-- Quantity threshold promotion: minimum_quantity is a positive package count.
ALTER TABLE product_promotions
    ADD COLUMN minimum_quantity INTEGER,
    ADD CONSTRAINT chk_product_promotions_minimum_quantity
        CHECK (minimum_quantity IS NULL OR minimum_quantity > 0);

ALTER TABLE catalog_product_promotions
    ADD COLUMN minimum_quantity INTEGER,
    ADD CONSTRAINT chk_catalog_product_promotions_minimum_quantity
        CHECK (minimum_quantity IS NULL OR minimum_quantity > 0);

-- Keep the legacy INDIVIDUAL bridge lossless while product_promotions remains
-- available. COMPANY promotions remain independent of this bridge.
CREATE OR REPLACE FUNCTION sync_legacy_promotion_to_individual_publication()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_product_id BIGINT;
    target_publication_id BIGINT;
BEGIN
    target_product_id := COALESCE(NEW.product_id, OLD.product_id);

    SELECT id
    INTO target_publication_id
    FROM catalog_product_publications
    WHERE product_id = target_product_id
      AND customer_type = 'INDIVIDUAL';

    IF target_publication_id IS NULL THEN
        RETURN COALESCE(NEW, OLD);
    END IF;

    IF TG_OP = 'DELETE' THEN
        DELETE FROM catalog_product_promotions
        WHERE publication_id = target_publication_id;
        RETURN OLD;
    END IF;

    INSERT INTO catalog_product_promotions (
        publication_id,
        promotional_price_cents,
        minimum_quantity,
        starts_at,
        ends_at,
        active,
        created_at,
        updated_at
    ) VALUES (
        target_publication_id,
        NEW.promotional_price_cents,
        NEW.minimum_quantity,
        NEW.starts_at,
        NEW.ends_at,
        NEW.active,
        NEW.created_at,
        NEW.updated_at
    )
    ON CONFLICT (publication_id)
    DO UPDATE SET
        promotional_price_cents = EXCLUDED.promotional_price_cents,
        minimum_quantity = EXCLUDED.minimum_quantity,
        starts_at = EXCLUDED.starts_at,
        ends_at = EXCLUDED.ends_at,
        active = EXCLUDED.active,
        updated_at = EXCLUDED.updated_at;

    RETURN NEW;
END
$$;

DROP TRIGGER trg_product_promotions_sync_individual_publication
    ON product_promotions;

CREATE TRIGGER trg_product_promotions_sync_individual_publication
AFTER INSERT OR UPDATE OF promotional_price_cents, minimum_quantity, starts_at, ends_at, active
OR DELETE
ON product_promotions
FOR EACH ROW
EXECUTE FUNCTION sync_legacy_promotion_to_individual_publication();
