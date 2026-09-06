-- Lecture pédagogique — Relie les sorties SALE à leurs lignes de commande et
-- protège les Products nécessaires aux Orders encore PENDING.
-- La table de garde créée ici n'est ni un stock réservé, ni un mouvement SALE :
-- elle exprime uniquement une dépendance temporaire empêchant DELETE Product.
-- ============================================================
-- FoodShop
-- Migration 047
-- SALE vers Order Item et protection Product / PENDING
-- ============================================================


-- Le lien reste nullable pour les mouvements historiques et les mouvements
-- autres que SALE. RESTRICT préserve la traçabilité d'un SALE : une ligne de
-- commande liée ne peut pas être supprimée tant que le mouvement existe.
ALTER TABLE stock_movements
    ADD COLUMN order_item_id BIGINT,
    ADD CONSTRAINT fk_stock_movement_order_item
        FOREIGN KEY (order_item_id)
        REFERENCES order_items(id)
        ON DELETE RESTRICT;

-- NOT VALID ne tente pas d'inventer un lien pour d'anciens SALE. PostgreSQL
-- applique néanmoins la règle aux nouveaux INSERT et aux lignes mises à jour :
-- SALE exige un Order Item ; les autres n'en acceptent aucun.
ALTER TABLE stock_movements
    ADD CONSTRAINT chk_stock_movement_sale_order_item
        CHECK (
            (movement_type = 'SALE' AND order_item_id IS NOT NULL)
            OR
            (movement_type <> 'SALE' AND order_item_id IS NULL)
        ) NOT VALID;

-- Une ligne de commande ne peut produire qu'un seul SALE. Les NULL historiques
-- et tous les mouvements autres que SALE sont exclus de cet index partiel.
CREATE UNIQUE INDEX uq_stock_movements_sale_order_item
    ON stock_movements (order_item_id)
    WHERE movement_type = 'SALE' AND order_item_id IS NOT NULL;

-- Une ligne représente le fait qu'une Order PENDING dépend encore d'un Product.
-- La clé primaire interdit les doublons pour un même couple. CASCADE nettoie les
-- gardes avec l'Order ; RESTRICT interdit la suppression du Product protégé.
CREATE TABLE pending_order_products (
    order_id BIGINT NOT NULL,
    product_id BIGINT NOT NULL,

    CONSTRAINT pk_pending_order_products
        PRIMARY KEY (order_id, product_id),

    CONSTRAINT fk_pending_order_product_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_pending_order_product_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE RESTRICT
);

-- La PK commence par order_id. Cet index inverse l'accès afin que PostgreSQL
-- trouve rapidement toutes les Orders PENDING bloquant un Product donné.
CREATE INDEX idx_pending_order_products_product_id
    ON pending_order_products (product_id);

-- Toute mutation d'une garde verrouille d'abord son Order. Pour un UPDATE qui
-- déplace la garde, les deux Orders sont verrouillées par ID croissant afin que
-- deux transactions concurrentes suivent toujours le même ordre. La validation
-- intervient ensuite sous ce verrou et voit donc le statut sérialisé de l'Order.
-- Une garde ajoutée directement doit correspondre à un véritable Order Item
-- non orphelin appartenant à une Order actuellement PENDING.
CREATE FUNCTION lock_and_validate_pending_order_product_guard()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM 1
        FROM orders
        WHERE id = NEW.order_id
        FOR UPDATE;
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM 1
        FROM orders
        WHERE id = OLD.order_id
        FOR UPDATE;
    ELSE
        PERFORM 1
        FROM orders
        WHERE id IN (OLD.order_id, NEW.order_id)
        ORDER BY id
        FOR UPDATE;
    END IF;

    IF TG_OP <> 'DELETE' THEN
        IF NOT EXISTS (
            SELECT 1
            FROM orders AS pending_order
            JOIN order_items AS item ON item.order_id = pending_order.id
            WHERE pending_order.id = NEW.order_id
              AND pending_order.status = 'PENDING'
              AND item.product_id = NEW.product_id
        ) THEN
            RAISE EXCEPTION 'pending Product guard requires a matching item in a PENDING Order'
                USING ERRCODE = 'check_violation';
        END IF;

        RETURN NEW;
    END IF;

    RETURN OLD;
END;
$$;

CREATE TRIGGER trg_lock_and_validate_pending_order_product_guard
    BEFORE INSERT OR UPDATE OR DELETE ON pending_order_products
    FOR EACH ROW
    EXECUTE FUNCTION lock_and_validate_pending_order_product_guard();

-- Une écriture Order Item doit se sérialiser avec la transition de statut de
-- son Order avant que la garde soit synchronisée. INSERT/DELETE verrouillent
-- une Order ; UPDATE verrouille l'ancienne et la nouvelle par ID croissant.
-- Le verrou est acquis avant les contrôles FK différés après le trigger, ce qui
-- conserve l'ordre global Order puis Product pour les nouvelles écritures.
CREATE FUNCTION lock_orders_for_order_item_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM 1
        FROM orders
        WHERE id = NEW.order_id
        FOR UPDATE;
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM 1
        FROM orders
        WHERE id = OLD.order_id
        FOR UPDATE;
    ELSE
        PERFORM 1
        FROM orders
        WHERE id IN (OLD.order_id, NEW.order_id)
        ORDER BY id
        FOR UPDATE;
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_lock_orders_for_order_item_mutation
    BEFORE INSERT OR UPDATE OR DELETE ON order_items
    FOR EACH ROW
    EXECUTE FUNCTION lock_orders_for_order_item_mutation();

-- Synchroniser la garde après chaque écriture Order Item. Une ligne PENDING ne
-- peut pas devenir orpheline : product_id NULL reste réservé à l'historique des
-- Orders ayant déjà quitté PENDING.
CREATE FUNCTION sync_pending_order_product_from_item()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    current_status order_status;
BEGIN
    IF TG_OP <> 'DELETE' THEN
        SELECT status
        INTO current_status
        FROM orders
        WHERE id = NEW.order_id;

        IF current_status = 'PENDING' AND NEW.product_id IS NULL THEN
            RAISE EXCEPTION 'a PENDING Order Item must reference a Product'
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;

    -- Après DELETE ou UPDATE, retirer l'ancienne dépendance. Le trigger de
    -- restauration plus bas la recrée si l'ancien couple est encore nécessaire.
    IF TG_OP IN ('DELETE', 'UPDATE') AND OLD.product_id IS NOT NULL THEN
        DELETE FROM pending_order_products
        WHERE order_id = OLD.order_id
          AND product_id = OLD.product_id;
    END IF;

    -- Après INSERT ou UPDATE, créer la dépendance du nouveau couple si l'Order
    -- est PENDING. ON CONFLICT rend cette synchronisation naturellement idempotente.
    IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.product_id IS NOT NULL THEN
        INSERT INTO pending_order_products (order_id, product_id)
        SELECT NEW.order_id, NEW.product_id
        FROM orders
        WHERE id = NEW.order_id
          AND status = 'PENDING'
        ON CONFLICT (order_id, product_id) DO NOTHING;
    END IF;

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_sync_pending_order_product_from_item
    AFTER INSERT OR UPDATE OR DELETE ON order_items
    FOR EACH ROW
    EXECUTE FUNCTION sync_pending_order_product_from_item();

-- Lorsqu'une Order devient PENDING, chaque ligne doit encore référencer un
-- Product et reçoit une garde. Lorsqu'elle quitte PENDING, toutes ses gardes
-- disparaissent dans la même transaction.
CREATE FUNCTION sync_pending_order_products_from_order()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status = 'PENDING' THEN
        IF EXISTS (
            SELECT 1
            FROM order_items
            WHERE order_id = NEW.id
              AND product_id IS NULL
        ) THEN
            RAISE EXCEPTION 'a PENDING Order cannot contain an orphaned Order Item'
                USING ERRCODE = 'check_violation';
        END IF;

        INSERT INTO pending_order_products (order_id, product_id)
        SELECT NEW.id, product_id
        FROM order_items
        WHERE order_id = NEW.id
          AND product_id IS NOT NULL
        ON CONFLICT (order_id, product_id) DO NOTHING;
    ELSE
        DELETE FROM pending_order_products
        WHERE order_id = NEW.id;
    END IF;

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_sync_pending_order_products_from_order
    AFTER UPDATE OF status ON orders
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION sync_pending_order_products_from_order();

-- Une suppression ou un déplacement SQL manuel d'une garde ne doit pas contourner
-- la protection. AFTER laisse les suppressions légitimes se produire après le
-- retrait d'un Item, une transition hors PENDING ou un DELETE CASCADE de l'Order ;
-- si l'ancien couple reste nécessaire, il est immédiatement restauré.
CREATE FUNCTION restore_required_pending_order_product_guard()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO pending_order_products (order_id, product_id)
    SELECT OLD.order_id, OLD.product_id
    FROM orders AS pending_order
    JOIN order_items AS item ON item.order_id = pending_order.id
    WHERE pending_order.id = OLD.order_id
      AND pending_order.status = 'PENDING'
      AND item.product_id = OLD.product_id
    ON CONFLICT (order_id, product_id) DO NOTHING;

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_restore_required_pending_order_product_guard
    AFTER DELETE OR UPDATE ON pending_order_products
    FOR EACH ROW
    EXECUTE FUNCTION restore_required_pending_order_product_guard();

-- Avant le backfill, refuser tout PENDING historiquement orphelin. Le snapshot
-- texte ne permet pas de retrouver honnêtement le Product qui a été supprimé.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM orders AS pending_order
        JOIN order_items AS item ON item.order_id = pending_order.id
        WHERE pending_order.status = 'PENDING'
          AND item.product_id IS NULL
    ) THEN
        RAISE EXCEPTION 'migration 047: PENDING Order Item has no reconstructible Product';
    END IF;
END;
$$;

-- Le backfill est déterministe : il copie exclusivement les couples Product/Order
-- encore présents dans les clés étrangères des Items PENDING.
INSERT INTO pending_order_products (order_id, product_id)
SELECT DISTINCT pending_order.id, item.product_id
FROM orders AS pending_order
JOIN order_items AS item ON item.order_id = pending_order.id
WHERE pending_order.status = 'PENDING'
  AND item.product_id IS NOT NULL
ON CONFLICT (order_id, product_id) DO NOTHING;
