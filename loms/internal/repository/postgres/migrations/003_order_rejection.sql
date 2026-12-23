-- +goose Up
ALTER TABLE loms.order_requests
ADD COLUMN rejection text NOT NULL DEFAULT ''
CHECK (rejection IN ('', 'missing', 'state', 'stock'));

-- +goose Down
ALTER TABLE loms.order_requests DROP COLUMN rejection;
