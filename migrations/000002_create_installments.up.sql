CREATE TABLE installments (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id     uuid        NOT NULL REFERENCES orders (id),
    seq          int         NOT NULL CHECK (seq BETWEEN 1 AND 4),
    amount_cents bigint      NOT NULL CHECK (amount_cents > 0),
    due_date     date        NOT NULL,
    status       text        NOT NULL DEFAULT 'pending',
    paid_at      timestamptz
);

CREATE INDEX idx_installments_order_id ON installments (order_id);
CREATE INDEX idx_installments_status_due_date ON installments (status, due_date);