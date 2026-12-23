-- +goose Up
ALTER TABLE loms.outbox ADD COLUMN sequence bigint;

WITH ordered AS (
    SELECT event_id, row_number() OVER (
        PARTITION BY order_id
        ORDER BY (status <> 'awaiting_payment'), event_id
    ) AS sequence
    FROM loms.outbox
)
UPDATE loms.outbox AS event
SET sequence = ordered.sequence, sent_at = NULL, lease_until = NULL
FROM ordered
WHERE event.event_id = ordered.event_id;

ALTER TABLE loms.outbox
    ALTER COLUMN sequence SET NOT NULL,
    ADD CONSTRAINT outbox_positive_sequence CHECK (sequence > 0),
    ADD CONSTRAINT outbox_order_sequence UNIQUE (order_id, sequence);

-- +goose Down
ALTER TABLE loms.outbox DROP COLUMN sequence;
