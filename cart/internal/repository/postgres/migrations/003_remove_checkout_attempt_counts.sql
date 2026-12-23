-- +goose Up
ALTER TABLE cart.checkouts DROP COLUMN rejections, DROP COLUMN attempts;

-- +goose Down
ALTER TABLE cart.checkouts
ADD COLUMN attempts bigint NOT NULL DEFAULT 1 CHECK (attempts >= 1),
ADD COLUMN rejections bigint NOT NULL DEFAULT 0 CHECK (rejections BETWEEN 0 AND attempts);
