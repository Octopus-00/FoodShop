-- Migration 071 : versionne le calcul des lignes Order/Invoice afin de
-- préserver l'historique et de préparer le modèle par conditionnement.

CREATE TYPE line_pricing_model AS ENUM ('LEGACY', 'PACKAGE_V2');

ALTER TABLE order_items
    ADD COLUMN pricing_model line_pricing_model NOT NULL DEFAULT 'LEGACY',
    ADD COLUMN package_weight_kg NUMERIC(12,3),
    DROP CONSTRAINT chk_order_item_line_ht_exact_calculation,
    ADD CONSTRAINT chk_order_item_pricing_structure CHECK (
        (pricing_model = 'LEGACY' AND package_weight_kg IS NULL)
        OR
        (pricing_model = 'PACKAGE_V2'
         AND quantity > 0
         AND quantity = TRUNC(quantity)
         AND product_unit IN ('PIECE', 'COLIS', 'BOUTEILLE', 'KG')
         AND (
             (product_unit = 'KG' AND package_weight_kg IS NOT NULL AND package_weight_kg > 0)
             OR
             (product_unit IN ('PIECE', 'COLIS', 'BOUTEILLE') AND package_weight_kg IS NULL)
         ))
    ),
    ADD CONSTRAINT chk_order_item_line_ht_exact_calculation CHECK (
        (pricing_model = 'LEGACY'
         AND line_ht_exact_cents = quantity * unit_price_cents)
        OR
        (pricing_model = 'PACKAGE_V2'
         AND line_ht_exact_cents = quantity
             * COALESCE(package_weight_kg, 1)
             * unit_price_cents)
    ) NOT VALID;

ALTER TABLE invoice_items
    ADD COLUMN pricing_model line_pricing_model NOT NULL DEFAULT 'LEGACY',
    ADD COLUMN package_weight_kg NUMERIC(12,3),
    DROP CONSTRAINT chk_invoice_item_line_ht_exact_calculation,
    ADD CONSTRAINT chk_invoice_item_pricing_structure CHECK (
        (pricing_model = 'LEGACY' AND package_weight_kg IS NULL)
        OR
        (pricing_model = 'PACKAGE_V2'
         AND quantity > 0
         AND quantity = TRUNC(quantity)
         AND product_unit IN ('PIECE', 'COLIS', 'BOUTEILLE', 'KG')
         AND (
             (product_unit = 'KG' AND package_weight_kg IS NOT NULL AND package_weight_kg > 0)
             OR
             (product_unit IN ('PIECE', 'COLIS', 'BOUTEILLE') AND package_weight_kg IS NULL)
         ))
    ),
    ADD CONSTRAINT chk_invoice_item_line_ht_exact_calculation CHECK (
        (pricing_model = 'LEGACY'
         AND line_ht_exact_cents = quantity * unit_price_cents)
        OR
        (pricing_model = 'PACKAGE_V2'
         AND line_ht_exact_cents = quantity
             * COALESCE(package_weight_kg, 1)
             * unit_price_cents)
    ) NOT VALID;
