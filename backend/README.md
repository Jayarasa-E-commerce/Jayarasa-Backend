# Jayarasa Backend

Jayarasa is a Go/Gin API for a storefront with a PostgreSQL database and Supabase Auth. Customers can browse the catalog, maintain a cart, and place delivery orders. Workers fulfill orders, and admins maintain the catalog and stock.

## Run locally

1. Install Go 1.26+ and the [Goose CLI](https://github.com/pressly/goose).
2. Copy `.env.example` to `.env`. Set `DATABASE_URL` to the Supabase direct or session-mode PostgreSQL connection string, `SUPABASE_URL` to the HTTPS project URL, and `SUPABASE_PUBLISHABLE_KEY` to the project's publishable key. Use a backend-only database connection and keep `.env` private.
3. In PowerShell, set `$env:DATABASE_URL` to the same connection string and run the migrations from `backend/`. For a fresh database, the Supabase project must already provide `auth.users`. Apply pending migrations through the existing Goose history on an existing database.

   ```powershell
   goose -dir migrations postgres "$env:DATABASE_URL" up
   go run .
   ```

4. Check `http://localhost:8080/health` and `http://localhost:8080/health/db`. `APP_PORT` defaults to `8080`. For a browser deployment, serve `/api` through the frontend's origin via a reverse proxy.

### Accounts and roles

Sign up and sign in with Supabase Auth. Send the confirmed account's **access token** as `Authorization: Bearer <access-token>` on protected requests. The first authenticated request (for example, `GET /api/me`) creates a `CUSTOMER` profile. To provision staff, have the verified account call `/api/me` first, then assign the role from the Supabase SQL editor using the user's verified UUID:

```sql
UPDATE public.users SET role = 'WORKER', updated_at = NOW() WHERE id = '<worker-uuid>';
UPDATE public.users SET role = 'ADMIN', updated_at = NOW() WHERE id = '<admin-uuid>';
```

## API

Responses with a body use `{"data": ...}` on success and `{"error": "..."}` on failure. Staff and admin list routes accept `page` (default `1`) and `limit` (default `25`, maximum `100`).

| Access | Method and path | Purpose |
| --- | --- | --- |
| Public | `GET /api/products`, `GET /api/products/:id` | Browse the active catalog. Product lists accept `search`, `category` (slug), `page`, and `limit`. |
| Public | `GET /api/categories`, `GET /api/categories/:id`, `GET /api/package-sizes`, `GET /api/package-sizes/:id` | Browse active categories and sizes. |
| Signed in | `GET /api/me` | Get the current profile and role. |
| Customer | `GET /api/cart`, `POST /api/cart/items` | Read your cart or add `product_variant_id` and `quantity`. |
| Customer | `PATCH /api/cart/items/:id`, `DELETE /api/cart/items/:id` | Set a line's `quantity` or remove it. |
| Customer | `POST /api/orders`, `GET /api/orders`, `GET /api/orders/:id` | Check out or read your own orders. |
| Worker | `GET /api/worker/orders`, `GET /api/worker/orders/:id`, `PATCH /api/worker/orders/:id/status` | Find orders, see packing details, and advance fulfillment. |
| Admin | `GET /api/admin/orders`, `GET /api/admin/orders/:id`, `POST /api/admin/orders/:id/cancel` | View or cancel orders. Both staff order lists accept `status`. |
| Admin | `GET`, `POST /api/admin/inventory-adjustments` | List stock adjustments (optionally filter by `product_variant_id`) or record an adjustment. |

### Checkout and fulfillment

`POST /api/orders` requires an `Idempotency-Key` header containing a UUID and a body such as:

```json
{"customer_name":"Example Customer","phone":"077 123 4567","delivery_address":"10 Test Street, Colombo"}
```

Checkout validates a Sri Lankan phone number, records the prices, deducts stock, and clears the cart in one transaction. Use the same key and delivery details when retrying the same checkout. Orders use cash on delivery with a zero delivery fee; the API does not collect or track payments.

Workers submit `{"status":"PROCESSING"}` to start fulfillment and progress one step at a time:

`PENDING` → `PROCESSING` → `READY_FOR_DISPATCH` → `DISPATCHED` → `COMPLETED`

An admin can cancel an order before it is dispatched. Cancellation returns stock to the order's recorded variants and creates inventory adjustment entries. Repeating the cancellation leaves stock unchanged. Legacy order lines with no variant ID cannot be automatically restocked.

### Admin catalog

The resources under `/api/admin` support `GET /resource`, `POST /resource`, `GET /resource/:id`, and `PUT /resource/:id`:

| Resource | Fields |
| --- | --- |
| `categories` | `name`, `slug`, optional `description` |
| `package-sizes` | `name`, `weight_grams` |
| `products` | `category_id`, `name`, `slug`, optional `description` and HTTP(S) `image_url` |
| `product-variants` | `product_id`, `package_size_id`, `price` as a decimal string, e.g. `"450.00"` |
| `suppliers` | `name`, optional `phone`, `email`, and `materials` |

New entries are active by default. For `PUT`, send the complete set of fields and `is_active`; set it to `false` to archive an entry. A variant's product and package size are fixed after creation. Stock starts at zero and is changed through inventory adjustments.

To change stock, send a UUID `Idempotency-Key` on `POST /api/admin/inventory-adjustments` with:

```json
{"product_variant_id":"<variant-uuid>","quantity":10,"adjustment_type":"RESTOCK","reason":"New delivery"}
```

`RESTOCK` takes a positive quantity, `DAMAGED` and `EXPIRED` take negative quantities, and `ADJUSTMENT` accepts either direction. Stock cannot fall below zero. A retry with the same key and adjustment returns the original audit entry without applying the change again.

## Tests

`go test ./...` compiles the project and runs the tests. To exercise the database-backed API, create a **fresh, disposable local PostgreSQL database** and run:

```powershell
$env:JAYARASA_TEST_DATABASE_URL = 'postgres://postgres:<password>@localhost:5432/jayarasa_test?sslmode=disable'
go test ./... -count=1
```

The test suite creates a stand-in for Supabase Auth and applies the SQL migrations. Use a fresh database for each run.
