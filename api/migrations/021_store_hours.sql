
CREATE TABLE store_hours (
    id BIGSERIAL PRIMARY KEY,

    day_of_week SMALLINT NOT NULL,

    open_time TIME,

    close_time TIME,

    closed BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_store_hours_day
        UNIQUE (day_of_week),

    CONSTRAINT chk_store_hours_day
        CHECK (day_of_week BETWEEN 1 AND 7),

    CONSTRAINT chk_store_hours_times
        CHECK (
            closed = TRUE
            OR (
                open_time IS NOT NULL
                AND close_time IS NOT NULL
                AND close_time > open_time
            )
        )
);

