-- +goose Up
ALTER TABLE public.users ADD COLUMN delivery_address VARCHAR(1000);

-- +goose Down
ALTER TABLE public.users DROP COLUMN delivery_address;
