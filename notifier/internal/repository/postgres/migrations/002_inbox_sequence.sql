-- +goose Up
ALTER TABLE notifier.inbox
    ADD COLUMN sequence bigint,
    ADD CONSTRAINT inbox_positive_sequence CHECK (sequence > 0),
    ADD CONSTRAINT inbox_order_sequence UNIQUE (order_id, sequence),
    DROP CONSTRAINT inbox_check;

-- +goose Down
UPDATE notifier.inbox SET processed_at = coalesce(processed_at, clock_timestamp()), lease_until = NULL
WHERE chat_id IS NULL;

ALTER TABLE notifier.inbox
    DROP COLUMN sequence,
    ADD CONSTRAINT inbox_check CHECK (chat_id IS NOT NULL OR processed_at IS NOT NULL);
