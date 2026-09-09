-- Lecture pédagogique — Une exception datée remplace le planning hebdomadaire
-- normal du Shop Company pour une date civile précise. L'absence de parent
-- signifie qu'aucune exception ne s'applique. Un parent sans plage signifie
-- que le Shop est fermé toute la journée ; un parent avec des plages décrit
-- exclusivement les horaires exceptionnels de cette date.
--
-- Ces tables restent distinctes de delivery_date_exceptions, qui décide si une
-- date peut être utilisée pour une livraison. Elles ne modifient ni les
-- horaires hebdomadaires, ni la configuration globale, ni les commandes.

-- La table parent porte l'identité et la future version de l'agrégat.
-- BIGSERIAL crée une séquence 64 bits ; PRIMARY KEY garantit un identifiant
-- unique et non NULL. DATE conserve la date civile, qui sera interprétée plus
-- tard dans store_settings.timezone par le code métier.
CREATE TABLE company_shop_date_exceptions (
    id BIGSERIAL PRIMARY KEY,

    exception_date DATE NOT NULL,

    reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Le futur verrouillage optimiste utilisera cette colonne. B0 ne crée
    -- volontairement aucun trigger et ne touche pas store_settings.updated_at.
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Une date civile possède au maximum une exception d'ouverture globale.
    -- UNIQUE crée aussi l'index B-tree utilisé pour la recherche par date.
    CONSTRAINT uq_company_shop_date_exceptions_date
        UNIQUE (exception_date)
);

-- Chaque ligne enfant représente une plage ouverte exceptionnelle. Zéro ligne
-- enfant reste valide et exprime une fermeture complète de la date parente.
CREATE TABLE company_shop_date_exception_ranges (
    id BIGSERIAL PRIMARY KEY,

    exception_id BIGINT NOT NULL,

    -- TIME WITHOUT TIME ZONE conserve une heure murale exacte. La valeur
    -- 24:00 reste autorisée comme close_time pour désigner la fin exclusive de
    -- la journée civile, sans la convertir en 23:59:59 ou en 00:00.
    open_time TIME WITHOUT TIME ZONE NOT NULL,
    close_time TIME WITHOUT TIME ZONE NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Les plages appartiennent entièrement au parent. Sa suppression efface
    -- atomiquement leurs lignes ; aucune plage orpheline ne peut subsister.
    CONSTRAINT fk_company_shop_exception_ranges_exception
        FOREIGN KEY (exception_id)
        REFERENCES company_shop_date_exceptions(id)
        ON DELETE CASCADE,

    -- Une plage doit avoir une durée strictement positive et ne peut pas
    -- traverser minuit. Ce CHECK refuse aussi un début à 24:00, mais la
    -- contrainte suivante documente et garantit séparément cette règle métier.
    CONSTRAINT chk_company_shop_exception_ranges_order
        CHECK (open_time < close_time),

    CONSTRAINT chk_company_shop_exception_ranges_start
        CHECK (open_time < TIME '24:00')
);

-- PostgreSQL ne crée pas automatiquement d'index sur la colonne qui référence
-- une clé étrangère. Cet index accélère la lecture des plages d'une exception,
-- les jointures parent/enfants et le travail de ON DELETE CASCADE.
CREATE INDEX idx_company_shop_exception_ranges_exception
    ON company_shop_date_exception_ranges (exception_id);

-- Cette exclusion garantit l'absence de chevauchement et d'adjacence, y
-- compris lorsque plusieurs transactions écrivent simultanément.
--
-- Chaque heure est convertie exactement en microsecondes. exception_id place
-- ensuite les plages de chaque parent dans un espace numérique distinct grâce
-- au pas 100000000000, supérieur aux 86400000000 microsecondes d'une journée.
-- NUMERIC n'a pas la limite de capacité du BIGINT : même un très grand
-- exception_id ne provoque donc ni overflow ni collision avec un autre parent.
-- numrange et son index GiST sont fournis nativement par PostgreSQL ; aucune
-- extension supplémentaire n'est nécessaire.
--
-- Les bornes '[]' sont intentionnelles pour la configuration : elles font
-- entrer en conflit les plages qui se chevauchent et celles qui se touchent.
-- L'évaluation métier conservera la sémantique [open_time, close_time), mais
-- 10:00–14:00 suivi de 14:00–18:00 devra être stocké comme 10:00–18:00.
ALTER TABLE company_shop_date_exception_ranges
    ADD CONSTRAINT ex_company_shop_exception_ranges_no_overlap_adj
        EXCLUDE USING gist (
            numrange(
                exception_id::NUMERIC * 100000000000
                    + EXTRACT(EPOCH FROM open_time) * 1000000,
                exception_id::NUMERIC * 100000000000
                    + EXTRACT(EPOCH FROM close_time) * 1000000,
                '[]'
            ) WITH &&
        );
