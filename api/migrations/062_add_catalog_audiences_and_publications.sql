-- Migration 062 : sépare les catalogues INDIVIDUAL et COMPANY sans dupliquer
-- l'identité physique des produits, leur stock ou leur image.
--
-- Cette migration est volontairement transitoire. Les colonnes category_id,
-- subcategory_id, price_cents et active de products ainsi que la table
-- product_promotions restent en place pour le runtime actuel.
-- LEGACY COMPATIBILITY ONLY : elles seront retirées ou neutralisées seulement
-- après le cutover Catalogue, Checkout et Admin vers les publications.

-- Mémoriser les cardinalités initiales permet de contrôler le backfill sans
-- coder en dur les nombres observés sur une base particulière.
CREATE TEMP TABLE catalog_062_initial_counts (
    categories_count BIGINT NOT NULL,
    subcategories_count BIGINT NOT NULL,
    products_count BIGINT NOT NULL,
    promotions_count BIGINT NOT NULL
) ON COMMIT DROP;

INSERT INTO catalog_062_initial_counts (
    categories_count,
    subcategories_count,
    products_count,
    promotions_count
)
SELECT
    (SELECT COUNT(*) FROM categories),
    (SELECT COUNT(*) FROM subcategories),
    (SELECT COUNT(*) FROM products),
    (SELECT COUNT(*) FROM product_promotions);

-- Les contraintes actuelles devraient déjà garantir ces préconditions. Ces
-- gardes rendent néanmoins le refus explicite si une ancienne base diverge.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM categories
        GROUP BY LOWER(name)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'migration 062: duplicate category names before audience backfill';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM subcategories
        GROUP BY category_id, LOWER(name)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'migration 062: duplicate subcategory names before audience backfill';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM products AS product
        LEFT JOIN subcategories AS subcategory
          ON subcategory.category_id = product.category_id
         AND subcategory.id = product.subcategory_id
        WHERE subcategory.id IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 062: product has inconsistent taxonomy';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM product_promotions AS promotion
        LEFT JOIN products AS product ON product.id = promotion.product_id
        WHERE product.id IS NULL
           OR promotion.promotional_price_cents <= 0
           OR promotion.promotional_price_cents >= product.price_cents
           OR (
               promotion.starts_at IS NOT NULL
               AND promotion.ends_at IS NOT NULL
               AND promotion.ends_at <= promotion.starts_at
           )
    ) THEN
        RAISE EXCEPTION 'migration 062: invalid product promotion before publication backfill';
    END IF;
END
$$;

-- customer_type réutilise l'enum existant afin que le vocabulaire Catalogue
-- reste exactement INDIVIDUAL / COMPANY. Le DEFAULT INDIVIDUAL est uniquement
-- une compatibilité temporaire pour les INSERT du runtime antérieur au cutover.
ALTER TABLE categories
    ADD COLUMN customer_type customer_type;

UPDATE categories
SET customer_type = 'INDIVIDUAL';

ALTER TABLE categories
    ALTER COLUMN customer_type SET NOT NULL,
    ALTER COLUMN customer_type SET DEFAULT 'INDIVIDUAL';

-- Le nom devient unique dans une audience, ce qui autorise le même libellé
-- dans les deux catalogues. La clé candidate sert aux FK composites.
DROP INDEX categories_name_ci_uidx;

-- Le nom historique de l'index est conservé pendant la transition : les
-- repositories actuels l'utilisent pour traduire proprement SQLSTATE 23505.
CREATE UNIQUE INDEX categories_name_ci_uidx
    ON categories (customer_type, LOWER(name));

ALTER TABLE categories
    ADD CONSTRAINT uq_categories_customer_type_id
        UNIQUE (customer_type, id);

-- Préallouer les IDs conserve une correspondance exacte source -> copie et ne
-- dépend jamais d'un rapprochement fragile par nom.
CREATE TEMP TABLE catalog_062_category_map (
    individual_category_id BIGINT PRIMARY KEY,
    company_category_id BIGINT NOT NULL UNIQUE
) ON COMMIT DROP;

INSERT INTO catalog_062_category_map (
    individual_category_id,
    company_category_id
)
SELECT
    category.id,
    NEXTVAL(PG_GET_SERIAL_SEQUENCE('categories', 'id'))
FROM categories AS category
WHERE category.customer_type = 'INDIVIDUAL'
ORDER BY category.id;

-- La copie COMPANY conserve active et les timestamps de sa source : elle
-- représente le même état initial, sans réécrire l'historique INDIVIDUAL.
INSERT INTO categories (
    id,
    name,
    active,
    created_at,
    updated_at,
    customer_type
)
SELECT
    mapping.company_category_id,
    category.name,
    category.active,
    category.created_at,
    category.updated_at,
    'COMPANY'
FROM categories AS category
JOIN catalog_062_category_map AS mapping
  ON mapping.individual_category_id = category.id
ORDER BY category.id;

ALTER TABLE subcategories
    ADD COLUMN customer_type customer_type;

UPDATE subcategories
SET customer_type = 'INDIVIDUAL';

ALTER TABLE subcategories
    ALTER COLUMN customer_type SET NOT NULL,
    ALTER COLUMN customer_type SET DEFAULT 'INDIVIDUAL';

-- La FK composite empêche une sous-catégorie COMPANY de référencer une
-- catégorie INDIVIDUAL. L'ancienne clé simple devient redondante.
ALTER TABLE subcategories
    DROP CONSTRAINT fk_subcategory_category,
    -- Le nom historique est conservé pour que le repository actuel continue
    -- d'identifier une suppression de Category encore utilisée.
    ADD CONSTRAINT fk_subcategory_category
        FOREIGN KEY (customer_type, category_id)
        REFERENCES categories (customer_type, id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT;

DROP INDEX subcategories_category_name_ci_uidx;

-- Comme pour Category, conserver le nom historique maintient la traduction
-- applicative des conflits jusqu'au cutover des repositories.
CREATE UNIQUE INDEX subcategories_category_name_ci_uidx
    ON subcategories (customer_type, category_id, LOWER(name));

-- La clé historique (category_id, id) reste nécessaire à la FK legacy de
-- products. Cette nouvelle clé candidate porte en plus l'audience.
ALTER TABLE subcategories
    ADD CONSTRAINT uq_subcategories_customer_type_category_id
        UNIQUE (customer_type, category_id, id);

CREATE TEMP TABLE catalog_062_subcategory_map (
    individual_subcategory_id BIGINT PRIMARY KEY,
    company_category_id BIGINT NOT NULL,
    company_subcategory_id BIGINT NOT NULL UNIQUE
) ON COMMIT DROP;

INSERT INTO catalog_062_subcategory_map (
    individual_subcategory_id,
    company_category_id,
    company_subcategory_id
)
SELECT
    subcategory.id,
    category_mapping.company_category_id,
    NEXTVAL(PG_GET_SERIAL_SEQUENCE('subcategories', 'id'))
FROM subcategories AS subcategory
JOIN catalog_062_category_map AS category_mapping
  ON category_mapping.individual_category_id = subcategory.category_id
WHERE subcategory.customer_type = 'INDIVIDUAL'
ORDER BY subcategory.id;

INSERT INTO subcategories (
    id,
    category_id,
    name,
    active,
    created_at,
    updated_at,
    customer_type
)
SELECT
    mapping.company_subcategory_id,
    mapping.company_category_id,
    subcategory.name,
    subcategory.active,
    subcategory.created_at,
    subcategory.updated_at,
    'COMPANY'
FROM subcategories AS subcategory
JOIN catalog_062_subcategory_map AS mapping
  ON mapping.individual_subcategory_id = subcategory.id
ORDER BY subcategory.id;

-- Une publication porte toutes les données qui peuvent diverger entre les
-- audiences. products reste l'identité physique et stocks reste global.
CREATE TABLE catalog_product_publications (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL,
    customer_type customer_type NOT NULL,
    category_id BIGINT NOT NULL,
    subcategory_id BIGINT NOT NULL,
    price_cents INTEGER NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_catalog_product_publications_product_customer_type
        UNIQUE (product_id, customer_type),

    -- CASCADE ne touche aucun historique : supprimer le Product physique
    -- supprime uniquement ses configurations Catalogue dépendantes. Les FK
    -- historiques SET NULL et pending_order_products RESTRICT restent intactes.
    CONSTRAINT fk_catalog_product_publication_product
        FOREIGN KEY (product_id)
        REFERENCES products (id)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,

    CONSTRAINT fk_catalog_product_publication_taxonomy
        FOREIGN KEY (customer_type, category_id, subcategory_id)
        REFERENCES subcategories (customer_type, category_id, id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT chk_catalog_product_publication_price_positive
        CHECK (price_cents > 0)
);

-- Cet index commence par l'audience, puis les filtres de visibilité et de
-- taxonomie. product_id stabilise et accélère les jointures/paginations futures.
CREATE INDEX idx_catalog_product_publications_audience_visibility
    ON catalog_product_publications (
        customer_type,
        active,
        category_id,
        subcategory_id,
        product_id
    );

-- La contrainte UNIQUE(product_id, customer_type) couvre déjà les recherches
-- commençant par product_id ; aucun index simple redondant n'est créé.

-- Chaque Product reçoit une publication INDIVIDUAL utilisant les IDs existants.
INSERT INTO catalog_product_publications (
    product_id,
    customer_type,
    category_id,
    subcategory_id,
    price_cents,
    active,
    created_at,
    updated_at
)
SELECT
    product.id,
    'INDIVIDUAL',
    product.category_id,
    product.subcategory_id,
    product.price_cents,
    product.active,
    product.created_at,
    product.updated_at
FROM products AS product
ORDER BY product.id;

-- La publication COMPANY utilise exclusivement les IDs préalloués dans les
-- tables de mapping, jamais un rapprochement par nom.
INSERT INTO catalog_product_publications (
    product_id,
    customer_type,
    category_id,
    subcategory_id,
    price_cents,
    active,
    created_at,
    updated_at
)
SELECT
    product.id,
    'COMPANY',
    category_mapping.company_category_id,
    subcategory_mapping.company_subcategory_id,
    product.price_cents,
    product.active,
    product.created_at,
    product.updated_at
FROM products AS product
JOIN catalog_062_category_map AS category_mapping
  ON category_mapping.individual_category_id = product.category_id
JOIN catalog_062_subcategory_map AS subcategory_mapping
  ON subcategory_mapping.individual_subcategory_id = product.subcategory_id
 AND subcategory_mapping.company_category_id = category_mapping.company_category_id
ORDER BY product.id;

-- La nouvelle table Promotion est propre à une publication. L'ancienne table
-- reste la source du runtime legacy jusqu'au cutover applicatif.
CREATE TABLE catalog_product_promotions (
    id BIGSERIAL PRIMARY KEY,
    publication_id BIGINT NOT NULL,
    promotional_price_cents INTEGER NOT NULL,
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_catalog_product_promotions_publication
        UNIQUE (publication_id),

    CONSTRAINT fk_catalog_product_promotion_publication
        FOREIGN KEY (publication_id)
        REFERENCES catalog_product_publications (id)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,

    CONSTRAINT chk_catalog_product_promotions_price_positive
        CHECK (promotional_price_cents > 0),

    CONSTRAINT chk_catalog_product_promotions_dates_order
        CHECK (
            starts_at IS NULL
            OR ends_at IS NULL
            OR ends_at > starts_at
        )
);

-- Verrouiller d'abord la publication donne un ordre de verrouillage commun aux
-- écritures Price et Promotion et rend la comparaison sûre sous concurrence.
CREATE FUNCTION enforce_catalog_promotion_below_publication_price()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    publication_price_cents INTEGER;
BEGIN
    SELECT price_cents
    INTO publication_price_cents
    FROM catalog_product_publications
    WHERE id = NEW.publication_id
    FOR UPDATE;

    IF FOUND AND NEW.promotional_price_cents >= publication_price_cents THEN
        RAISE EXCEPTION
            USING ERRCODE = '23514',
                  CONSTRAINT = 'chk_catalog_product_promotion_below_publication_price',
                  MESSAGE = 'catalog promotion price must be below publication price';
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_catalog_product_promotions_below_publication_price
BEFORE INSERT OR UPDATE OF publication_id, promotional_price_cents
ON catalog_product_promotions
FOR EACH ROW
EXECUTE FUNCTION enforce_catalog_promotion_below_publication_price();

CREATE FUNCTION enforce_catalog_publication_price_above_promotion()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    promotion_price_cents INTEGER;
BEGIN
    SELECT promotional_price_cents
    INTO promotion_price_cents
    FROM catalog_product_promotions
    WHERE publication_id = NEW.id;

    IF FOUND AND promotion_price_cents >= NEW.price_cents THEN
        RAISE EXCEPTION
            USING ERRCODE = '23514',
                  CONSTRAINT = 'chk_catalog_product_promotion_below_publication_price',
                  MESSAGE = 'catalog promotion price must be below publication price';
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_catalog_product_publications_price_above_promotion
BEFORE UPDATE OF price_cents
ON catalog_product_publications
FOR EACH ROW
WHEN (OLD.price_cents IS DISTINCT FROM NEW.price_cents)
EXECUTE FUNCTION enforce_catalog_publication_price_above_promotion();

-- Chaque promotion historique est copiée sur les deux publications. Les dates,
-- l'état et les timestamps sont conservés fidèlement.
INSERT INTO catalog_product_promotions (
    publication_id,
    promotional_price_cents,
    starts_at,
    ends_at,
    active,
    created_at,
    updated_at
)
SELECT
    publication.id,
    promotion.promotional_price_cents,
    promotion.starts_at,
    promotion.ends_at,
    promotion.active,
    promotion.created_at,
    promotion.updated_at
FROM product_promotions AS promotion
JOIN catalog_product_publications AS publication
  ON publication.product_id = promotion.product_id
ORDER BY promotion.id, publication.customer_type;

-- Vérifier les cardinalités et toutes les égalités du backfill avant COMMIT.
DO $$
DECLARE
    initial catalog_062_initial_counts%ROWTYPE;
BEGIN
    SELECT * INTO STRICT initial FROM catalog_062_initial_counts;

    IF (SELECT COUNT(*) FROM categories WHERE customer_type = 'INDIVIDUAL')
       <> initial.categories_count
       OR (SELECT COUNT(*) FROM categories WHERE customer_type = 'COMPANY')
       <> initial.categories_count THEN
        RAISE EXCEPTION 'migration 062: category backfill count mismatch';
    END IF;

    IF (SELECT COUNT(*) FROM subcategories WHERE customer_type = 'INDIVIDUAL')
       <> initial.subcategories_count
       OR (SELECT COUNT(*) FROM subcategories WHERE customer_type = 'COMPANY')
       <> initial.subcategories_count THEN
        RAISE EXCEPTION 'migration 062: subcategory backfill count mismatch';
    END IF;

    IF (SELECT COUNT(*) FROM catalog_product_publications WHERE customer_type = 'INDIVIDUAL')
       <> initial.products_count
       OR (SELECT COUNT(*) FROM catalog_product_publications WHERE customer_type = 'COMPANY')
       <> initial.products_count THEN
        RAISE EXCEPTION 'migration 062: publication backfill count mismatch';
    END IF;

    IF (SELECT COUNT(*) FROM catalog_product_promotions AS promotion
        JOIN catalog_product_publications AS publication ON publication.id = promotion.publication_id
        WHERE publication.customer_type = 'INDIVIDUAL') <> initial.promotions_count
       OR (SELECT COUNT(*) FROM catalog_product_promotions AS promotion
           JOIN catalog_product_publications AS publication ON publication.id = promotion.publication_id
           WHERE publication.customer_type = 'COMPANY') <> initial.promotions_count THEN
        RAISE EXCEPTION 'migration 062: promotion backfill count mismatch';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM products AS product
        JOIN catalog_product_publications AS publication
          ON publication.product_id = product.id
        WHERE publication.price_cents <> product.price_cents
           OR publication.active <> product.active
    ) THEN
        RAISE EXCEPTION 'migration 062: publication does not preserve product state';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM catalog_product_publications AS publication
        JOIN subcategories AS subcategory
          ON subcategory.id = publication.subcategory_id
        WHERE publication.customer_type <> subcategory.customer_type
           OR publication.category_id <> subcategory.category_id
    ) THEN
        RAISE EXCEPTION 'migration 062: cross-audience publication detected';
    END IF;
END
$$;

-- NEXTVAL a déjà avancé les séquences pendant les copies. Ces SETVAL rendent la
-- garantie explicite, y compris sur une base fraîche sans Taxonomy.
SELECT SETVAL(
    PG_GET_SERIAL_SEQUENCE('categories', 'id'),
    COALESCE((SELECT MAX(id) FROM categories), 1),
    EXISTS (SELECT 1 FROM categories)
);

SELECT SETVAL(
    PG_GET_SERIAL_SEQUENCE('subcategories', 'id'),
    COALESCE((SELECT MAX(id) FROM subcategories), 1),
    EXISTS (SELECT 1 FROM subcategories)
);

-- Compatibilité Admin transitoire : les écrans Products existants écrivent
-- encore les colonnes legacy. Leur écriture alimente uniquement la publication
-- INDIVIDUAL correspondante ; COMPANY reste une configuration indépendante.
-- Catalogue et Checkout ne relisent jamais les colonnes legacy comme autorité.
CREATE FUNCTION sync_legacy_product_to_individual_publication()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO catalog_product_publications (
        product_id,
        customer_type,
        category_id,
        subcategory_id,
        price_cents,
        active,
        created_at,
        updated_at
    ) VALUES (
        NEW.id,
        'INDIVIDUAL',
        NEW.category_id,
        NEW.subcategory_id,
        NEW.price_cents,
        NEW.active,
        NEW.created_at,
        NEW.updated_at
    )
    ON CONFLICT (product_id, customer_type)
    DO UPDATE SET
        category_id = EXCLUDED.category_id,
        subcategory_id = EXCLUDED.subcategory_id,
        price_cents = EXCLUDED.price_cents,
        active = EXCLUDED.active,
        updated_at = EXCLUDED.updated_at;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_products_sync_individual_publication
AFTER INSERT OR UPDATE OF category_id, subcategory_id, price_cents, active
ON products
FOR EACH ROW
EXECUTE FUNCTION sync_legacy_product_to_individual_publication();

-- Même pont transitoire pour Promotions. La suppression d'une promotion
-- legacy supprime uniquement la promotion INDIVIDUAL, jamais celle COMPANY.
CREATE FUNCTION sync_legacy_promotion_to_individual_publication()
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
        starts_at,
        ends_at,
        active,
        created_at,
        updated_at
    ) VALUES (
        target_publication_id,
        NEW.promotional_price_cents,
        NEW.starts_at,
        NEW.ends_at,
        NEW.active,
        NEW.created_at,
        NEW.updated_at
    )
    ON CONFLICT (publication_id)
    DO UPDATE SET
        promotional_price_cents = EXCLUDED.promotional_price_cents,
        starts_at = EXCLUDED.starts_at,
        ends_at = EXCLUDED.ends_at,
        active = EXCLUDED.active,
        updated_at = EXCLUDED.updated_at;

    RETURN NEW;
END
$$;

CREATE TRIGGER trg_product_promotions_sync_individual_publication
AFTER INSERT OR UPDATE OF promotional_price_cents, starts_at, ends_at, active
OR DELETE
ON product_promotions
FOR EACH ROW
EXECUTE FUNCTION sync_legacy_promotion_to_individual_publication();
