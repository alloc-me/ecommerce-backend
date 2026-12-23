-- +goose Up
CREATE SCHEMA cart;

CREATE TABLE cart.carts (
    user_id uuid PRIMARY KEY,
    version bigint NOT NULL DEFAULT 0 CHECK (version >= 0)
);

CREATE TABLE cart.items (
    user_id uuid NOT NULL REFERENCES cart.carts (user_id),
    sku text COLLATE "C" NOT NULL,
    count integer NOT NULL CHECK (count BETWEEN 1 AND 1000),
    PRIMARY KEY (user_id, sku)
);

CREATE TABLE cart.checkouts (
    request_id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES cart.carts (user_id),
    items jsonb NOT NULL CHECK (jsonb_typeof(items) = 'array' AND jsonb_array_length(items) > 0),
    order_id uuid,
    attempts bigint NOT NULL DEFAULT 1 CHECK (attempts >= 1)
);

CREATE UNIQUE INDEX one_pending_checkout_per_cart ON cart.checkouts (user_id) WHERE order_id IS NULL;

-- +goose Down
DROP TABLE cart.checkouts;
DROP TABLE cart.items;
DROP TABLE cart.carts;
DROP SCHEMA cart;
