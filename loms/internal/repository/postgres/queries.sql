-- name: CreateProduct :one
INSERT INTO loms.products (sku, name, price, active)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetProduct :one
SELECT * FROM loms.products WHERE sku = $1;

-- name: UpdateProduct :one
UPDATE loms.products SET name = $2, price = $3, active = $4 WHERE sku = $1
RETURNING *;

-- name: ListProducts :many
SELECT * FROM loms.products WHERE sku > sqlc.arg(after_sku) ORDER BY sku LIMIT sqlc.arg(page_limit);

-- name: GetStock :one
SELECT available FROM loms.stocks WHERE sku = $1;

-- name: SetStock :execrows
INSERT INTO loms.stocks (sku, available) VALUES ($1, $2)
ON CONFLICT (sku) DO UPDATE SET available = excluded.available
WHERE excluded.available <= 1000000000 - stocks.reserved;

-- name: GetReceipt :one
SELECT sku, count FROM loms.receipts WHERE operation_id = sqlc.arg(operation_id)::text::uuid;

-- name: CreateReceipt :execrows
INSERT INTO loms.receipts (operation_id, sku, count)
VALUES (sqlc.arg(operation_id)::text::uuid, sqlc.arg(sku), sqlc.arg(count))
ON CONFLICT (operation_id) DO NOTHING;

-- name: IncrementStock :execrows
INSERT INTO loms.stocks (sku, available)
SELECT sqlc.arg(sku)::text, sqlc.arg(count)::integer
WHERE sqlc.arg(count)::integer <= sqlc.arg(stock_limit)::integer
ON CONFLICT (sku) DO UPDATE SET available = stocks.available + excluded.available
WHERE excluded.available <= sqlc.arg(stock_limit)::integer - stocks.available - stocks.reserved;

-- name: ReserveStock :execrows
UPDATE loms.stocks SET available = available - sqlc.arg(count)::integer, reserved = reserved + sqlc.arg(count)::integer
WHERE sku = sqlc.arg(sku)::text AND available >= sqlc.arg(count)::integer;

-- name: ReleaseStock :execrows
UPDATE loms.stocks SET available = available + sqlc.arg(count)::integer, reserved = reserved - sqlc.arg(count)::integer
WHERE sku = sqlc.arg(sku)::text AND reserved >= sqlc.arg(count)::integer;

-- name: ConsumeStock :execrows
UPDATE loms.stocks SET reserved = reserved - sqlc.arg(count)::integer
WHERE sku = sqlc.arg(sku)::text AND reserved >= sqlc.arg(count)::integer;

-- name: EnsureOrderRequest :exec
INSERT INTO loms.order_requests (user_id, request_id)
VALUES (sqlc.arg(user_id)::text::uuid, sqlc.arg(request_id)::text::uuid)
ON CONFLICT (user_id, request_id) DO NOTHING;

-- name: LockOrderRequest :one
SELECT rejection FROM loms.order_requests
WHERE user_id = sqlc.arg(user_id)::text::uuid AND request_id = sqlc.arg(request_id)::text::uuid
FOR UPDATE;

-- name: RejectOrderRequest :exec
UPDATE loms.order_requests SET rejection = sqlc.arg(rejection)
WHERE user_id = sqlc.arg(user_id)::text::uuid AND request_id = sqlc.arg(request_id)::text::uuid;

-- name: CreateOrder :exec
INSERT INTO loms.orders (order_id, user_id, request_id, snapshot)
VALUES (sqlc.arg(order_id)::text::uuid, sqlc.arg(user_id)::text::uuid, sqlc.arg(request_id)::text::uuid, sqlc.arg(snapshot));

-- name: GetOrder :one
SELECT version, snapshot FROM loms.orders WHERE order_id = sqlc.arg(order_id)::text::uuid;

-- name: LockOrder :one
SELECT version, snapshot FROM loms.orders WHERE order_id = sqlc.arg(order_id)::text::uuid FOR UPDATE;

-- name: GetOrderByRequest :one
SELECT version, snapshot FROM loms.orders
WHERE user_id = sqlc.arg(user_id)::text::uuid AND request_id = sqlc.arg(request_id)::text::uuid;

-- name: ListOrders :many
SELECT version, snapshot FROM loms.orders
WHERE user_id = sqlc.arg(user_id)::text::uuid AND order_id > coalesce(nullif(sqlc.arg(after_id)::text, '')::uuid, '00000000-0000-0000-0000-000000000000'::uuid)
ORDER BY order_id LIMIT sqlc.arg(page_limit);

-- name: UpdateOrder :execrows
UPDATE loms.orders SET version = version + 1, snapshot = sqlc.arg(snapshot)
WHERE order_id = sqlc.arg(order_id)::text::uuid AND version = sqlc.arg(version);

-- name: Enqueue :exec
INSERT INTO loms.outbox (event_id, order_id, user_id, status, sequence)
SELECT sqlc.arg(event_id)::text::uuid, sqlc.arg(order_id)::text::uuid,
       sqlc.arg(user_id)::text::uuid, sqlc.arg(status)::text, coalesce(max(sequence), 0) + 1
FROM loms.outbox
WHERE order_id = sqlc.arg(order_id)::text::uuid;

-- name: Claim :one
UPDATE loms.outbox AS job
SET lease_until = clock_timestamp() + make_interval(secs => sqlc.arg(ttl_seconds)::double precision),
    attempts = job.attempts + 1
FROM (
    SELECT event_id FROM loms.outbox
    WHERE sent_at IS NULL AND available_at <= clock_timestamp()
      AND (lease_until IS NULL OR lease_until <= clock_timestamp())
    ORDER BY available_at, event_id
    FOR UPDATE SKIP LOCKED LIMIT 1
) AS candidate
WHERE job.event_id = candidate.event_id
RETURNING job.event_id::text AS event_id, job.order_id::text AS order_id, job.user_id::text AS user_id, job.status, job.sequence, job.attempts;

-- name: MarkSent :exec
UPDATE loms.outbox SET sent_at = clock_timestamp(), lease_until = NULL
WHERE event_id = sqlc.arg(event_id)::text::uuid AND attempts = sqlc.arg(attempts)
  AND sent_at IS NULL AND lease_until > clock_timestamp();

-- name: Retry :exec
UPDATE loms.outbox SET available_at = clock_timestamp() + make_interval(secs => sqlc.arg(retry_seconds)::double precision), lease_until = NULL
WHERE event_id = sqlc.arg(event_id)::text::uuid AND attempts = sqlc.arg(attempts)
  AND sent_at IS NULL AND lease_until > clock_timestamp();
