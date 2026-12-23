-- name: EnsureCart :exec
INSERT INTO cart.carts (user_id) VALUES (sqlc.arg(user_id)::text::uuid)
ON CONFLICT (user_id) DO NOTHING;

-- name: LockCart :one
SELECT version FROM cart.carts WHERE user_id = sqlc.arg(user_id)::text::uuid FOR UPDATE;

-- name: IncrementVersion :exec
UPDATE cart.carts SET version = version + 1 WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: ListItems :many
SELECT sku, count FROM cart.items WHERE user_id = sqlc.arg(user_id)::text::uuid ORDER BY sku;

-- name: AddItem :execrows
INSERT INTO cart.items (user_id, sku, count)
SELECT sqlc.arg(user_id)::text::uuid, sqlc.arg(sku)::text, sqlc.arg(count)::integer
WHERE sqlc.arg(count)::integer <= sqlc.arg(stock_limit)::integer
ON CONFLICT (user_id, sku)
DO UPDATE SET count = items.count + excluded.count
WHERE items.count + excluded.count <= sqlc.arg(stock_limit)::integer;

-- name: SetItem :exec
INSERT INTO cart.items (user_id, sku, count)
VALUES (sqlc.arg(user_id)::text::uuid, sqlc.arg(sku), sqlc.arg(count))
ON CONFLICT (user_id, sku) DO UPDATE SET count = excluded.count;

-- name: DeleteItem :execrows
DELETE FROM cart.items WHERE user_id = sqlc.arg(user_id)::text::uuid AND sku = sqlc.arg(sku);

-- name: ClearCart :execrows
DELETE FROM cart.items WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: GetCheckout :one
SELECT user_id::text AS user_id, items, coalesce(order_id::text, '')::text AS order_id
FROM cart.checkouts WHERE request_id = sqlc.arg(request_id)::text::uuid;

-- name: CreateCheckout :execrows
INSERT INTO cart.checkouts (request_id, user_id, items)
VALUES (sqlc.arg(request_id)::text::uuid, sqlc.arg(user_id)::text::uuid, sqlc.arg(items))
ON CONFLICT DO NOTHING;

-- name: HasPendingCheckout :one
SELECT EXISTS (
    SELECT 1 FROM cart.checkouts WHERE user_id = sqlc.arg(user_id)::text::uuid AND order_id IS NULL
)::boolean;

-- name: FinishCheckout :exec
UPDATE cart.checkouts SET order_id = sqlc.arg(order_id)::text::uuid
WHERE request_id = sqlc.arg(request_id)::text::uuid AND order_id IS NULL;

-- name: AbortCheckout :exec
DELETE FROM cart.checkouts
WHERE request_id = sqlc.arg(request_id)::text::uuid AND order_id IS NULL;
