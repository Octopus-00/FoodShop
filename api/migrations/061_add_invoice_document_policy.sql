-- Une facture doit conserver le contrat documentaire choisi au moment de son
-- émission. Cette donnée évite de déduire plus tard la politique depuis une
-- date, le statut courant de l'Order, la présence d'un PDF ou des snapshots
-- Packaging, qui ne constituent pas des preuves fiables de son origine.

-- La colonne est d'abord nullable afin de séparer l'évolution du schéma du
-- backfill. Aucun DEFAULT n'est défini : chaque future création d'Invoice doit
-- choisir explicitement sa politique documentaire.
ALTER TABLE invoices
    ADD COLUMN document_policy TEXT;

-- Toutes les factures déjà présentes sont antérieures à l'activation du
-- contrat Packaging. Elles gardent donc le rendu standard invoice-v1, quels
-- que soient leur type de client, leur statut ou la présence d'un PDF.
UPDATE invoices
SET document_policy = 'STANDARD_V1';

-- CHECK limite le vocabulaire aux deux contrats validés. STANDARD_V1 couvre
-- les factures historiques et les factures Individual. La seconde valeur sera
-- attribuée aux nouvelles factures Company lors de la bascule fonctionnelle.
ALTER TABLE invoices
    ADD CONSTRAINT chk_invoices_document_policy
        CHECK (document_policy IN ('STANDARD_V1', 'COMPANY_PACKAGING_V2')),
    -- Le backfill ayant classé chaque ligne existante, NULL n'est plus un état
    -- valide. L'absence de DEFAULT force aussi les INSERT à rester explicites.
    ALTER COLUMN document_policy SET NOT NULL;
