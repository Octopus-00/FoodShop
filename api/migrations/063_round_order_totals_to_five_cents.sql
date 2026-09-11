-- ============================================================
-- FoodShop
-- Migration 063
-- Politique d'arrondi du total HT des commandes
-- ============================================================

-- Une politique explicite permet de conserver les montants historiques au
-- centime tout en appliquant l'arrondi espèces aux nouvelles commandes. Elle
-- évite qu'une mise à jour ultérieure d'un ancien statut ne rende la ligne
-- invalide sans recalculer aucun snapshot financier.
ALTER TABLE orders
    ADD COLUMN total_ht_rounding_policy TEXT;

UPDATE orders
SET total_ht_rounding_policy = 'CENT';

ALTER TABLE orders
    ALTER COLUMN total_ht_rounding_policy SET DEFAULT 'CASH_0_05',
    ALTER COLUMN total_ht_rounding_policy SET NOT NULL,
    ADD CONSTRAINT chk_orders_total_ht_rounding_policy
        CHECK (total_ht_rounding_policy IN ('CENT', 'CASH_0_05'));

ALTER TABLE orders
    DROP CONSTRAINT chk_orders_total_ht_rounding,
    ADD CONSTRAINT chk_orders_total_ht_rounding
        CHECK (
            (total_ht_rounding_policy = 'CENT'
                AND total_ht_cents = ROUND(total_ht_exact_cents, 0))
            OR
            (total_ht_rounding_policy = 'CASH_0_05'
                AND total_ht_cents = ROUND(total_ht_exact_cents / 5, 0) * 5)
        );
