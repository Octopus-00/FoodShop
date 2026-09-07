-- Une facture sans PDF conserve les trois colonnes à NULL. Lorsqu'un futur
-- PDF officiel sera généré, sa clé Storage, son empreinte binaire SHA-256 et
-- la version du modèle devront être enregistrées ensemble.

-- La migration refuse de qualifier arbitrairement un ancien pdf_path : sans
-- fichier vérifié, ni empreinte, ni version de modèle, aucun backfill fiable
-- n'est possible.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices WHERE pdf_path IS NOT NULL) THEN
        RAISE EXCEPTION 'migration 053: existing invoice PDF paths require manual integrity backfill';
    END IF;
END;
$$;

ALTER TABLE invoices
    -- BYTEA conserve les 32 octets bruts de SHA-256, pas leur représentation
    -- hexadécimale. La colonne reste NULL tant qu'aucun PDF n'existe.
    ADD COLUMN pdf_sha256 BYTEA,
    -- Cette valeur identifiera le layout ayant produit l'artefact, par exemple
    -- invoice-v1. Elle ne reçoit volontairement aucune valeur par défaut.
    ADD COLUMN pdf_template_version VARCHAR(50),
    -- CHECK autorise exactement deux états cohérents : tout NULL, ou un
    -- artefact complet. BTRIM refuse les clés et versions vides ou composées
    -- uniquement d'espaces ; OCTET_LENGTH impose un SHA-256 brut de 32 octets.
    ADD CONSTRAINT chk_invoice_pdf_artifact CHECK (
        (
            pdf_path IS NULL AND
            pdf_sha256 IS NULL AND
            pdf_template_version IS NULL
        ) OR (
            pdf_path IS NOT NULL AND
            pdf_path = BTRIM(pdf_path) AND
            pdf_path <> '' AND
            pdf_sha256 IS NOT NULL AND
            OCTET_LENGTH(pdf_sha256) = 32 AND
            pdf_template_version IS NOT NULL AND
            pdf_template_version = BTRIM(pdf_template_version) AND
            pdf_template_version <> ''
        )
    );
