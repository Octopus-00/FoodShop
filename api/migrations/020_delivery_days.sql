
CREATE TABLE delivery_days (
    id BIGSERIAL PRIMARY KEY,

    day_of_week SMALLINT NOT NULL,

    active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_delivery_day
        UNIQUE (day_of_week),

    CONSTRAINT chk_delivery_day_of_week
        CHECK (day_of_week BETWEEN 1 AND 7)
);

