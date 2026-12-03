-- +goose Up
ALTER TABLE public.orders ADD COLUMN checkout_key UUID;
ALTER TABLE public.orders ADD CONSTRAINT orders_customer_checkout_key_unique UNIQUE (customer_id, checkout_key);

-- +goose Down
ALTER TABLE public.orders DROP COLUMN checkout_key;
