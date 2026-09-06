-- Lecture pédagogique — Préserve les fractions de centime nécessaires aux calculs.
-- NUMERIC est décimal et exact : aucun FLOAT, REAL ou DOUBLE PRECISION n'est utilisé.
-- Dépendances : order_items/orders (013/012), invoices/invoice_items/
-- invoice_vat_summaries (016/017/018) et les snapshots TVA complétés par 040.
-- ============================================================
-- FoodShop
-- Migration 046
-- Représentation monétaire exacte Orders / Invoices
-- ============================================================


-- Refuser un historique de facturation incohérent plutôt que de le corriger.
-- Les totaux de facture et de ligne déjà enregistrés restent des faits historiques.
-- Une facture existante sans ventilation fiscale ne permettrait pas de reconstruire
-- honnêtement sa base exacte par taux : la migration s'arrête alors explicitement.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM invoices
        WHERE total_ttc_cents <> total_ht_cents + total_vat_cents
    ) THEN
        RAISE EXCEPTION 'migration 046: inconsistent historical invoice totals';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM invoice_items
        WHERE total_ttc_cents <> total_ht_cents + total_vat_cents
    ) THEN
        RAISE EXCEPTION 'migration 046: inconsistent historical invoice item totals';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM invoices AS invoice
        WHERE NOT EXISTS (
            SELECT 1
            FROM invoice_vat_summaries AS summary
            WHERE summary.invoice_id = invoice.id
        )
    ) THEN
        RAISE EXCEPTION 'migration 046: historical invoice has no VAT summary';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM invoices AS invoice
        WHERE invoice.total_ht_cents <> (
                  SELECT COALESCE(SUM(summary.taxable_base_cents), 0)
                  FROM invoice_vat_summaries AS summary
                  WHERE summary.invoice_id = invoice.id
              )
           OR invoice.total_vat_cents <> (
                  SELECT COALESCE(SUM(summary.vat_amount_cents), 0)
                  FROM invoice_vat_summaries AS summary
                  WHERE summary.invoice_id = invoice.id
              )
    ) THEN
        RAISE EXCEPTION 'migration 046: historical invoice VAT summary differs from invoice totals';
    END IF;
END;
$$;

-- NUMERIC(22,3) offre 19 chiffres avant la virgule et trois après.
-- Il contient donc exactement quantity NUMERIC(12,3) multipliée par le plus
-- grand unit_price_cents INTEGER positif.
ALTER TABLE order_items
    ADD COLUMN line_ht_exact_cents NUMERIC(22,3);

-- L'ancien line_total_cents est la seule précision historiquement connue.
-- Le copier conserve ce fait sans inventer d'anciennes fractions de centime.
UPDATE order_items
SET line_ht_exact_cents = line_total_cents;

ALTER TABLE order_items
    ALTER COLUMN line_ht_exact_cents SET NOT NULL,
    ADD CONSTRAINT chk_order_item_line_ht_exact
        CHECK (line_ht_exact_cents >= 0),
    -- Pour les nouvelles lignes, la base exacte est obligatoirement la
    -- multiplication décimale quantity × unit_price_cents.
    -- NOT VALID préserve les lignes historiques backfillées depuis leur total connu.
    ADD CONSTRAINT chk_order_item_line_ht_exact_calculation
        CHECK (line_ht_exact_cents = quantity * unit_price_cents) NOT VALID;

-- line_total_cents reste un snapshot arrondi utile à l'affichage historique.
-- Il n'est plus la source de vérité du total global : celle-ci est la somme
-- des valeurs line_ht_exact_cents, avant un seul arrondi final.

-- NUMERIC(24,3) offre 21 chiffres entiers et trois décimales : il contient
-- la somme maximale théorique de 150 lignes NUMERIC(22,3).
-- NUMERIC(21,0) conserve les totaux finaux comme nombres entiers de centimes.
ALTER TABLE orders
    ADD COLUMN total_ht_exact_cents NUMERIC(24,3),
    ADD COLUMN total_ht_cents NUMERIC(21,0),
    ADD COLUMN total_vat_cents NUMERIC(21,0),
    ADD COLUMN total_ttc_cents NUMERIC(21,0);

-- Reconstituer les Orders historiques depuis les seules données connues :
-- 1. sommer les bases exactes conservées ;
-- 2. grouper ces bases par taux de TVA ;
-- 3. arrondir une seule fois la TVA de chaque taux ;
-- 4. sommer les TVA de taux, puis calculer TTC = HT + TVA.
WITH order_bases AS (
    SELECT orders.id AS order_id,
           COALESCE(SUM(items.line_ht_exact_cents), 0)::NUMERIC(24,3)
               AS total_ht_exact_cents
    FROM orders
    LEFT JOIN order_items AS items ON items.order_id = orders.id
    GROUP BY orders.id
),
vat_bases AS (
    SELECT items.order_id,
           items.vat_rate,
           SUM(items.line_ht_exact_cents)::NUMERIC(24,3) AS taxable_base_exact_cents
    FROM order_items AS items
    GROUP BY items.order_id, items.vat_rate
),
order_vat AS (
    SELECT vat_bases.order_id,
           SUM(ROUND(vat_bases.taxable_base_exact_cents * vat_bases.vat_rate / 100, 0))
               ::NUMERIC(21,0) AS total_vat_cents
    FROM vat_bases
    GROUP BY vat_bases.order_id
)
UPDATE orders
SET total_ht_exact_cents = order_bases.total_ht_exact_cents,
    total_ht_cents = ROUND(order_bases.total_ht_exact_cents, 0),
    total_vat_cents = COALESCE(order_vat.total_vat_cents, 0),
    total_ttc_cents = ROUND(order_bases.total_ht_exact_cents, 0)
                      + COALESCE(order_vat.total_vat_cents, 0)
FROM order_bases
LEFT JOIN order_vat ON order_vat.order_id = order_bases.order_id
WHERE orders.id = order_bases.order_id;

ALTER TABLE orders
    ALTER COLUMN total_ht_exact_cents SET NOT NULL,
    ALTER COLUMN total_ht_cents SET NOT NULL,
    ALTER COLUMN total_vat_cents SET NOT NULL,
    ALTER COLUMN total_ttc_cents SET NOT NULL,
    ADD CONSTRAINT chk_orders_total_ht_exact_nonnegative
        CHECK (total_ht_exact_cents >= 0),
    ADD CONSTRAINT chk_orders_total_ht_nonnegative
        CHECK (total_ht_cents >= 0),
    ADD CONSTRAINT chk_orders_total_vat_nonnegative
        CHECK (total_vat_cents >= 0),
    ADD CONSTRAINT chk_orders_total_ttc_nonnegative
        CHECK (total_ttc_cents >= 0),
    ADD CONSTRAINT chk_orders_total_ht_rounding
        CHECK (total_ht_cents = ROUND(total_ht_exact_cents, 0)),
    ADD CONSTRAINT chk_orders_total_ttc_coherence
        CHECK (total_ttc_cents = total_ht_cents + total_vat_cents);

-- Les Invoice Items restent des snapshots. Leur base exacte est préservée,
-- mais leur TVA arrondie par ligne ne devient pas la source fiscale autoritaire.
ALTER TABLE invoice_items
    ADD COLUMN line_ht_exact_cents NUMERIC(22,3);

UPDATE invoice_items
SET line_ht_exact_cents = total_ht_cents;

ALTER TABLE invoice_items
    ALTER COLUMN total_ht_cents TYPE NUMERIC(21,0) USING total_ht_cents::NUMERIC(21,0),
    ALTER COLUMN total_vat_cents TYPE NUMERIC(21,0) USING total_vat_cents::NUMERIC(21,0),
    ALTER COLUMN total_ttc_cents TYPE NUMERIC(21,0) USING total_ttc_cents::NUMERIC(21,0),
    ALTER COLUMN line_ht_exact_cents SET NOT NULL,
    ADD CONSTRAINT chk_invoice_item_line_ht_exact
        CHECK (line_ht_exact_cents >= 0),
    ADD CONSTRAINT chk_invoice_item_line_ht_exact_calculation
        CHECK (line_ht_exact_cents = quantity * unit_price_cents) NOT VALID,
    ADD CONSTRAINT chk_invoice_item_total_coherence
        CHECK (total_ttc_cents = total_ht_cents + total_vat_cents);

-- Chaque VAT Summary est la source fiscale autoritaire pour un taux :
-- taxable_base_exact_cents conserve la base exacte du groupe et
-- vat_amount_cents conserve sa TVA finale, arrondie une seule fois au centime.
ALTER TABLE invoice_vat_summaries
    ADD COLUMN taxable_base_exact_cents NUMERIC(24,3);

UPDATE invoice_vat_summaries
SET taxable_base_exact_cents = taxable_base_cents;

ALTER TABLE invoice_vat_summaries
    ALTER COLUMN taxable_base_cents TYPE NUMERIC(21,0)
        USING taxable_base_cents::NUMERIC(21,0),
    ALTER COLUMN vat_amount_cents TYPE NUMERIC(21,0)
        USING vat_amount_cents::NUMERIC(21,0),
    ALTER COLUMN taxable_base_exact_cents SET NOT NULL,
    ADD CONSTRAINT chk_invoice_vat_summary_exact_base
        CHECK (taxable_base_exact_cents >= 0),
    ADD CONSTRAINT chk_invoice_vat_summary_base_rounding
        CHECK (taxable_base_cents = ROUND(taxable_base_exact_cents, 0));

-- Les totaux Invoice sont les résultats finaux arrondis en centimes.
-- Leur cohérence arithmétique est désormais garantie par PostgreSQL.
ALTER TABLE invoices
    ALTER COLUMN total_ht_cents TYPE NUMERIC(21,0) USING total_ht_cents::NUMERIC(21,0),
    ALTER COLUMN total_vat_cents TYPE NUMERIC(21,0) USING total_vat_cents::NUMERIC(21,0),
    ALTER COLUMN total_ttc_cents TYPE NUMERIC(21,0) USING total_ttc_cents::NUMERIC(21,0),
    ADD CONSTRAINT chk_invoice_total_coherence
        CHECK (total_ttc_cents = total_ht_cents + total_vat_cents);
