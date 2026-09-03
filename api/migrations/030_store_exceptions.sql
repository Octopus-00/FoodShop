
CREATE TABLE store_exceptions (
    id BIGSERIAL PRIMARY KEY,

    exception_date DATE NOT NULL UNIQUE,

    closed BOOLEAN NOT NULL DEFAULT TRUE,

    open_time TIME,

    close_time TIME,

    reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_store_exception_hours
        CHECK (
            closed = TRUE
            OR (
                open_time IS NOT NULL
                AND close_time IS NOT NULL
                AND close_time > open_time
            )
        )
);

