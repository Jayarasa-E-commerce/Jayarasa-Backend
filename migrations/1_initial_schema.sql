-- +goose Up

-- =========================================================
-- ENUM TYPES
-- =========================================================

CREATE TYPE user_role AS ENUM (
    'CUSTOMER',
    'ADMIN',
    'WORKER'
);

CREATE TYPE order_status AS ENUM (
    'PENDING',
    'PROCESSING',
    'READY_FOR_DISPATCH',
    'DISPATCHED',
    'COMPLETED',
    'CANCELLED'
);

CREATE TYPE inventory_adjustment_type AS ENUM (
    'RESTOCK',
    'ADJUSTMENT',
    'DAMAGED',
    'EXPIRED'
);


-- =========================================================
-- USERS
-- =========================================================

CREATE TABLE users (
    id UUID PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE,

    email VARCHAR(255) NOT NULL,
    full_name VARCHAR(150),
    phone VARCHAR(30),

    role user_role NOT NULL DEFAULT 'CUSTOMER',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT users_email_unique UNIQUE (email)
);


-- =========================================================
-- CATEGORIES
-- =========================================================

CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(100) NOT NULL,
    slug VARCHAR(120) NOT NULL,
    description TEXT,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT categories_name_unique UNIQUE (name),
    CONSTRAINT categories_slug_unique UNIQUE (slug)
);


-- =========================================================
-- PACKAGE SIZES
-- =========================================================

CREATE TABLE package_sizes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(50) NOT NULL,
    weight_grams INTEGER NOT NULL,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT package_sizes_name_unique UNIQUE (name),
    CONSTRAINT package_sizes_weight_positive
        CHECK (weight_grams > 0)
);


-- =========================================================
-- PRODUCTS
-- =========================================================

CREATE TABLE products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    category_id UUID NOT NULL
        REFERENCES categories(id)
        ON DELETE RESTRICT,

    name VARCHAR(200) NOT NULL,
    slug VARCHAR(220) NOT NULL,
    description TEXT,

    image_url TEXT,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT products_slug_unique UNIQUE (slug)
);


-- =========================================================
-- PRODUCT VARIANTS
-- =========================================================

CREATE TABLE product_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    product_id UUID NOT NULL
        REFERENCES products(id)
        ON DELETE CASCADE,

    package_size_id UUID NOT NULL
        REFERENCES package_sizes(id)
        ON DELETE RESTRICT,

    price NUMERIC(12,2) NOT NULL,
    stock_quantity INTEGER NOT NULL DEFAULT 0,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT product_variants_unique_size
        UNIQUE (product_id, package_size_id),

    CONSTRAINT product_variants_price_positive
        CHECK (price >= 0),

    CONSTRAINT product_variants_stock_non_negative
        CHECK (stock_quantity >= 0)
);


-- =========================================================
-- CARTS
-- =========================================================

CREATE TABLE carts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL
        REFERENCES users(id)
        ON DELETE CASCADE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT carts_user_unique UNIQUE (user_id)
);


-- =========================================================
-- CART ITEMS
-- =========================================================

CREATE TABLE cart_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    cart_id UUID NOT NULL
        REFERENCES carts(id)
        ON DELETE CASCADE,

    product_variant_id UUID NOT NULL
        REFERENCES product_variants(id)
        ON DELETE RESTRICT,

    quantity INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT cart_items_variant_unique
        UNIQUE (cart_id, product_variant_id),

    CONSTRAINT cart_items_quantity_positive
        CHECK (quantity > 0)
);


-- =========================================================
-- ORDERS
-- =========================================================

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    order_number VARCHAR(30) NOT NULL,

    customer_id UUID NOT NULL
        REFERENCES users(id)
        ON DELETE RESTRICT,

    status order_status NOT NULL DEFAULT 'PENDING',

    customer_name VARCHAR(150) NOT NULL,
    phone VARCHAR(30) NOT NULL,
    delivery_address TEXT NOT NULL,

    subtotal NUMERIC(12,2) NOT NULL,
    delivery_fee NUMERIC(12,2) NOT NULL DEFAULT 0,
    total NUMERIC(12,2) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT orders_order_number_unique
        UNIQUE (order_number),

    CONSTRAINT orders_subtotal_non_negative
        CHECK (subtotal >= 0),

    CONSTRAINT orders_delivery_fee_non_negative
        CHECK (delivery_fee >= 0),

    CONSTRAINT orders_total_non_negative
        CHECK (total >= 0)
);


-- =========================================================
-- ORDER ITEMS
-- =========================================================

CREATE TABLE order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    order_id UUID NOT NULL
        REFERENCES orders(id)
        ON DELETE CASCADE,

    product_variant_id UUID
        REFERENCES product_variants(id)
        ON DELETE RESTRICT,

    -- Snapshot values
    product_name VARCHAR(200) NOT NULL,
    package_size_name VARCHAR(50) NOT NULL,

    unit_price NUMERIC(12,2) NOT NULL,
    quantity INTEGER NOT NULL,
    subtotal NUMERIC(12,2) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT order_items_price_non_negative
        CHECK (unit_price >= 0),

    CONSTRAINT order_items_quantity_positive
        CHECK (quantity > 0),

    CONSTRAINT order_items_subtotal_non_negative
        CHECK (subtotal >= 0)
);


-- =========================================================
-- SUPPLIERS
-- =========================================================

CREATE TABLE suppliers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(150) NOT NULL,
    phone VARCHAR(30),
    email VARCHAR(255),
    materials TEXT,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT suppliers_name_unique UNIQUE (name)
);


-- =========================================================
-- INVENTORY ADJUSTMENTS
-- =========================================================

CREATE TABLE inventory_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    product_variant_id UUID NOT NULL
        REFERENCES product_variants(id)
        ON DELETE RESTRICT,

    quantity INTEGER NOT NULL,

    adjustment_type inventory_adjustment_type NOT NULL,

    reason TEXT,

    created_by UUID
        REFERENCES users(id)
        ON DELETE SET NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT inventory_adjustments_quantity_non_zero
        CHECK (quantity <> 0)
);


-- =========================================================
-- INDEXES
-- =========================================================

CREATE INDEX idx_products_category_id
    ON products(category_id);

CREATE INDEX idx_products_active
    ON products(is_active);

CREATE INDEX idx_product_variants_product_id
    ON product_variants(product_id);

CREATE INDEX idx_product_variants_active
    ON product_variants(is_active);

CREATE INDEX idx_cart_items_cart_id
    ON cart_items(cart_id);

CREATE INDEX idx_orders_customer_id
    ON orders(customer_id);

CREATE INDEX idx_orders_status
    ON orders(status);

CREATE INDEX idx_orders_created_at
    ON orders(created_at DESC);

CREATE INDEX idx_order_items_order_id
    ON order_items(order_id);

CREATE INDEX idx_inventory_adjustments_variant_id
    ON inventory_adjustments(product_variant_id);

CREATE INDEX idx_inventory_adjustments_created_at
    ON inventory_adjustments(created_at DESC);


-- +goose Down

DROP TABLE IF EXISTS inventory_adjustments;
DROP TABLE IF EXISTS suppliers;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS cart_items;
DROP TABLE IF EXISTS carts;
DROP TABLE IF EXISTS product_variants;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS package_sizes;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS users;

DROP TYPE IF EXISTS inventory_adjustment_type;
DROP TYPE IF EXISTS order_status;
DROP TYPE IF EXISTS user_role;
