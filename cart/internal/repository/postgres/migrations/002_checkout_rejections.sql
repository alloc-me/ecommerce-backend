-- +goose Up
ALTER TABLE cart.checkouts ADD COLUMN rejections bigint NOT NULL DEFAULT 0
    CHECK (rejections BETWEEN 0 AND attempts);

-- +goose Down
ALTER TABLE cart.checkouts DROP COLUMN rejections;
