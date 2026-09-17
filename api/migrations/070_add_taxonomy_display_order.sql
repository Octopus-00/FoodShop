-- Migration 070 : ajoute un ordre métier persistant aux catégories et
-- sous-catégories. Les positions commencent à 1 et le backfill reproduit
-- exactement l'ordre historique de l'Admin, jusque-là défini par les IDs.

ALTER TABLE categories
    ADD COLUMN display_order INTEGER;

WITH ordered_categories AS (
    SELECT
        id,
        ROW_NUMBER() OVER (
            PARTITION BY customer_type
            ORDER BY id
        )::INTEGER AS display_order
    FROM categories
)
UPDATE categories AS category
SET display_order = ordered.display_order
FROM ordered_categories AS ordered
WHERE ordered.id = category.id;

ALTER TABLE categories
    ALTER COLUMN display_order SET NOT NULL,
    ADD CONSTRAINT chk_categories_display_order_positive
        CHECK (display_order > 0),
    ADD CONSTRAINT uq_categories_customer_type_display_order
        UNIQUE (customer_type, display_order)
        DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE subcategories
    ADD COLUMN display_order INTEGER;

WITH ordered_subcategories AS (
    SELECT
        id,
        ROW_NUMBER() OVER (
            PARTITION BY customer_type, category_id
            ORDER BY id
        )::INTEGER AS display_order
    FROM subcategories
)
UPDATE subcategories AS subcategory
SET display_order = ordered.display_order
FROM ordered_subcategories AS ordered
WHERE ordered.id = subcategory.id;

ALTER TABLE subcategories
    ALTER COLUMN display_order SET NOT NULL,
    ADD CONSTRAINT chk_subcategories_display_order_positive
        CHECK (display_order > 0),
    ADD CONSTRAINT uq_subcategories_customer_type_category_display_order
        UNIQUE (customer_type, category_id, display_order)
        DEFERRABLE INITIALLY IMMEDIATE;

-- Les INSERT historiques n'indiquent pas de position. Le trigger sérialise
-- les créations, puis place toute nouvelle catégorie à la fin de son audience.
-- Le verrou de table est volontairement global : les créations de taxonomie
-- sont rares et cette solution évite toute collision entre MAX et INSERT.
CREATE FUNCTION assign_category_display_order()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.display_order IS NULL THEN
        LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE;
        SELECT COALESCE(MAX(category.display_order), 0) + 1
        INTO NEW.display_order
        FROM categories AS category
        WHERE category.customer_type = NEW.customer_type;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_categories_assign_display_order
BEFORE INSERT ON categories
FOR EACH ROW
EXECUTE FUNCTION assign_category_display_order();

-- Le verrou du parent sérialise seulement les créations appartenant au même
-- couple audience/catégorie. Chaque parent conserve une séquence indépendante.
CREATE FUNCTION assign_subcategory_display_order()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF (TG_OP = 'INSERT' AND NEW.display_order IS NULL)
       OR (TG_OP = 'UPDATE' AND (
           NEW.customer_type IS DISTINCT FROM OLD.customer_type
           OR NEW.category_id IS DISTINCT FROM OLD.category_id
       )) THEN
        PERFORM 1
        FROM categories AS category
        WHERE category.customer_type = NEW.customer_type
          AND category.id = NEW.category_id
        FOR UPDATE;

        SELECT COALESCE(MAX(subcategory.display_order), 0) + 1
        INTO NEW.display_order
        FROM subcategories AS subcategory
        WHERE subcategory.customer_type = NEW.customer_type
          AND subcategory.category_id = NEW.category_id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_subcategories_assign_display_order
BEFORE INSERT ON subcategories
FOR EACH ROW
EXECUTE FUNCTION assign_subcategory_display_order();

CREATE TRIGGER trg_subcategories_reassign_display_order
BEFORE UPDATE OF customer_type, category_id ON subcategories
FOR EACH ROW
EXECUTE FUNCTION assign_subcategory_display_order();
