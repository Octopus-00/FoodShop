-- Lecture pédagogique — Aligne le total HT arrondi d'une ligne de commande
-- avec les capacités exactes introduites par la migration 046.
-- Dépendance : 046_preserve_exact_order_invoice_money.sql fournit
-- order_items.line_ht_exact_cents en NUMERIC(22,3).
-- ============================================================
-- FoodShop
-- Migration 049
-- Alignement du total HT arrondi des Order Items
-- ============================================================


-- Une ligne historique peut avoir été créée avant que PostgreSQL ne contrôle
-- explicitement l'arrondi. Elle constitue alors un snapshot déjà enregistré :
-- la migration le signale mais ne remplace jamais silencieusement sa valeur.
-- La contrainte ajoutée plus bas est donc NOT VALID : elle s'applique aux
-- nouvelles écritures sans exiger la réécriture des lignes historiques.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM order_items
        WHERE line_total_cents <> ROUND(line_ht_exact_cents, 0)
    ) THEN
        RAISE NOTICE 'migration 049: historical Order Item line total differs from rounded exact amount; preserved as historical snapshot';
    END IF;
END;
$$;

-- NUMERIC(21,0) stocke un entier décimal exact pouvant contenir les montants
-- produits par le domaine Money. USING décrit explicitement la conversion de
-- l'ancien INTEGER vers ce nouveau type, sans modifier sa valeur numérique.
-- La contrainte chk_order_item_line_total créée par 013 reste en place et
-- continue de garantir line_total_cents >= 0 après le changement de type.
ALTER TABLE order_items
    ALTER COLUMN line_total_cents TYPE NUMERIC(21,0)
        USING line_total_cents::NUMERIC(21,0);

-- line_ht_exact_cents reste la source exacte. line_total_cents est uniquement
-- son arrondi au centime, avec la même fonction ROUND que les totaux Orders.
-- NOT VALID préserve un éventuel historique antérieur, mais PostgreSQL contrôle
-- immédiatement toute nouvelle ligne et toute future modification concernée.
ALTER TABLE order_items
    ADD CONSTRAINT chk_order_item_line_total_rounding
        CHECK (line_total_cents = ROUND(line_ht_exact_cents, 0)) NOT VALID;
