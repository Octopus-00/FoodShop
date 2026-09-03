
CREATE TABLE order_events (
    id BIGSERIAL PRIMARY KEY,

    order_id BIGINT NOT NULL,

    event_type order_event_type NOT NULL,

    created_by_user_id BIGINT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_order_event_order
        FOREIGN KEY (order_id)
        REFERENCES orders(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_order_event_user
        FOREIGN KEY (created_by_user_id)
        REFERENCES users(id)
        ON DELETE SET NULL
);

