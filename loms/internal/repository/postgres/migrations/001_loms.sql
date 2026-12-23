-- +goose Up
CREATE SCHEMA loms;

CREATE TABLE loms.products (
    sku text COLLATE "C" PRIMARY KEY CHECK (sku ~ '^[A-Z0-9][A-Z0-9_-]{0,63}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    price integer NOT NULL CHECK (price BETWEEN 1 AND 1000000),
    active boolean NOT NULL
);

CREATE TABLE loms.stocks (
    sku text COLLATE "C" PRIMARY KEY REFERENCES loms.products (sku),
    available integer NOT NULL DEFAULT 0 CHECK (available >= 0),
    reserved integer NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    CHECK (available::bigint + reserved <= 1000000000)
);

CREATE TABLE loms.receipts (
    operation_id uuid PRIMARY KEY,
    sku text COLLATE "C" NOT NULL REFERENCES loms.products (sku),
    count integer NOT NULL CHECK (count BETWEEN 1 AND 1000000000)
);

CREATE TABLE loms.order_requests (
    user_id uuid NOT NULL,
    request_id uuid NOT NULL,
    PRIMARY KEY (user_id, request_id)
);

CREATE TABLE loms.orders (
    order_id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    request_id uuid NOT NULL,
    version bigint NOT NULL DEFAULT 0 CHECK (version >= 0),
    snapshot jsonb NOT NULL CHECK (
        jsonb_typeof(snapshot -> 'Items') = 'array' AND
        jsonb_typeof(snapshot -> 'History') = 'array' AND
        jsonb_typeof(snapshot -> 'Payments') = 'array' AND
        (snapshot ->> 'TotalAmountMinor')::bigint BETWEEN 1 AND 4294967295 AND
        snapshot ->> 'Status' IN ('awaiting_payment', 'payment_pending', 'paid', 'cancelled', 'failed')
    ),
    UNIQUE (user_id, request_id),
    FOREIGN KEY (user_id, request_id) REFERENCES loms.order_requests (user_id, request_id)
);
CREATE INDEX orders_by_user ON loms.orders (user_id, order_id);

CREATE TABLE loms.outbox (
    event_id uuid PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES loms.orders (order_id),
    user_id uuid NOT NULL,
    status text NOT NULL CHECK (status IN ('awaiting_payment', 'paid', 'cancelled', 'failed')),
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    attempts bigint NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    sent_at timestamptz
);
CREATE INDEX outbox_ready ON loms.outbox (available_at, event_id) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE loms.outbox;
DROP TABLE loms.orders;
DROP TABLE loms.order_requests;
DROP TABLE loms.receipts;
DROP TABLE loms.stocks;
DROP TABLE loms.products;
DROP SCHEMA loms;
