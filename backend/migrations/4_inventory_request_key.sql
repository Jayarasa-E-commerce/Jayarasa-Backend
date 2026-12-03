-- +goose Up
ALTER TABLE inventory_adjustments
    ADD COLUMN request_key UUID,
    ADD CONSTRAINT inventory_adjustments_admin_request_key UNIQUE (created_by, request_key);

-- +goose Down
ALTER TABLE inventory_adjustments
    DROP CONSTRAINT inventory_adjustments_admin_request_key,
    DROP COLUMN request_key;
