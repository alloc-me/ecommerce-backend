-- +goose Up
CREATE SCHEMA notifier;

CREATE TABLE notifier.bindings (
    user_id uuid PRIMARY KEY,
    chat_id bigint NOT NULL CHECK (chat_id <> 0)
);

CREATE TABLE notifier.inbox (
    event_id uuid PRIMARY KEY,
    order_id uuid NOT NULL,
    user_id uuid NOT NULL,
    status text NOT NULL CHECK (status IN ('awaiting_payment', 'payment_pending', 'paid', 'cancelled', 'failed')),
    chat_id bigint CHECK (chat_id <> 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    attempts bigint NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    processed_at timestamptz,
    CHECK (chat_id IS NOT NULL OR processed_at IS NOT NULL)
);
CREATE INDEX inbox_ready ON notifier.inbox (available_at, event_id) WHERE processed_at IS NULL;

-- +goose Down
DROP TABLE notifier.inbox;
DROP TABLE notifier.bindings;
DROP SCHEMA notifier;
