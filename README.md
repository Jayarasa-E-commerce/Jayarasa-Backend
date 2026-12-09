# Jayarasa Backend

Jayarasa is a Go/Gin API for a storefront with a PostgreSQL database and Supabase Auth. Customers can browse the catalog, maintain a cart, and place delivery orders. Workers fulfill orders, and admins maintain the catalog and stock.

## Run locally

1. Install Go 1.26+ and the [Goose CLI](https://github.com/pressly/goose).
2. Copy `.env.example` to `.env`. Go requires `DATABASE_URL`, the Supabase direct or session-mode PostgreSQL connection string. Set `SUPABASE_URL` to the HTTPS project URL and `SUPABASE_PUBLISHABLE_KEY` to the project's publishable key. For browser sign-in, set `SESSION_ENCRYPTION_KEY` to the output of `openssl rand -base64 32`. Set `APP_ORIGIN` to the storefront's public origin (default `http://localhost:5173`; use HTTPS in production). Keep the database URL and session key in the backend environment. Use the same session key on every API instance.
3. In PowerShell, set `$env:DATABASE_URL` to the same connection string and run the migrations from `backend/`. For a fresh database, the Supabase project must already provide `auth.users`. Apply pending migrations through the existing Goose history on an existing database.

   ```powershell
   goose -dir migrations postgres "$env:DATABASE_URL" up
   go run .
   ```

4. Check `http://localhost:8080/health` and `http://localhost:8080/health/db`. `APP_PORT` defaults to `8080`. For a browser deployment, serve `/api` through the frontend's origin via a reverse proxy.

### Accounts and roles

Customers register with `email` and `password` through `POST /api/auth/signup`. A `202` response directs them to sign in with the same credentials. Account creation and sign-in do not require a confirmation email or manual approval.

Accounts sign in through `POST /api/auth/signin` with `email` and `password`. Go signs in to Supabase Auth, stores encrypted provider tokens in PostgreSQL, and sets a seven-day `HttpOnly` cookie. `GET /api/me` restores the profile and renews provider tokens as needed. `POST /api/auth/signout` invalidates the Go session and clears the cookie. Auth requests and cookie-authenticated writes require an `Origin` header matching `APP_ORIGIN`; the browser sends it automatically.

The storefront uses that cookie for cart, order, and staff requests. It sends the displayed profile ID in `X-Account-ID` so Go can reject a stale tab with `412` if the browser's signed-in account changes. A missing or expired session returns `401`; a signed-in account with the wrong role receives `403`.

Existing API clients can send a Supabase access token as `Authorization: Bearer <access-token>`. The first authenticated request creates a `CUSTOMER` profile. To provision staff, have the intended account sign in first, then assign the role from the Supabase SQL editor using its Supabase user UUID:

```sql
UPDATE public.users SET role = 'WORKER', updated_at = NOW() WHERE id = '<worker-uuid>';
UPDATE public.users SET role = 'ADMIN', updated_at = NOW() WHERE id = '<admin-uuid>';
```

### Supabase email and password setup

In the [Supabase Auth Providers settings](https://supabase.com/dashboard/project/_/auth/providers), enable the email provider and new user sign-ups. For an existing project, set `SUPABASE_SECRET_KEY` in the Go backend environment to the project's [secret API key](https://supabase.com/dashboard/project/_/settings/api-keys/) (or legacy `service_role` key), then restart Go. Go uses that key to create accounts without sending email even if **Confirm email** is on. Keep the key in the backend only.

With `SUPABASE_SECRET_KEY` configured, eligible customers who signed up under the previous confirmation requirement can sign in with their original password. After Supabase verifies the password, Go completes account setup using the same Supabase user ID, then starts the session through the normal password sign-in. The backend database connection needs read access to `auth.users` and `auth.identities` for that lookup. Without the key, a customer whose account still needs confirmation sees “Account setup is incomplete.” Previously issued confirmation links still work until they expire or the account is confirmed.

For a fresh project with no pending accounts, you can instead turn off **Confirm email** and leave `SUPABASE_SECRET_KEY` unset. With the local Supabase CLI, set `enable_confirmations = false` under `[auth.email]` in `supabase/config.toml`.

## API

Responses with a body use `{"data": ...}` on success and `{"error": "..."}` on failure. Staff and admin list routes accept `page` (default `1`) and `limit` (default `25`, maximum `100`).

| Access | Method and path | Purpose |
| --- | --- | --- |
| Public | `GET /api/products`, `GET /api/products/:id` | Browse the active catalog. Product lists accept `search`, `category` (slug), `page`, and `limit`. |
| Public | `GET /api/categories`, `GET /api/categories/:id`, `GET /api/package-sizes`, `GET /api/package-sizes/:id` | Browse active categories and sizes. |
| Storefront | `POST /api/auth/signup` | Register with email and password (`202`). |
| Storefront | `POST /api/auth/confirm` | Verify a previously issued confirmation link (`204`). |
| Storefront | `POST /api/auth/signin`, `POST /api/auth/signout` | Start or end a browser session. |
| Signed in | `GET /api/me` | Get the current profile and role. |
| Signed in | `PATCH /api/me` | Update your full name, Sri Lankan phone number, or delivery address. Send `full_name`, `phone`, or `delivery_address` as strings. Omit fields to keep them or send an empty string to clear them. |
| Customer | `GET /api/cart`, `POST /api/cart/items` | Read your cart or add `product_variant_id` and `quantity`. |
| Customer | `PATCH /api/cart/items/:id`, `DELETE /api/cart/items/:id` | Set a line's `quantity` or remove it. |
| Customer | `POST /api/orders`, `GET /api/orders`, `GET /api/orders/:id` | Check out or read your own orders. |
| Customer | `GET /api/orders/track?reference=JR-...` | Track your own order by order number (case-insensitive) or UUID. |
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

The **Track Order** page looks up an order by its checkout number or UUID. The tracking endpoint returns its current status, `updated_at`, and order details. It returns `404` if the reference does not match an order in the signed-in customer's account.

An admin can cancel an order before it is dispatched. Cancellation returns stock to the order's recorded variants and creates inventory adjustment entries. Repeating the cancellation leaves stock unchanged. Legacy order lines with no variant ID cannot be automatically restocked.

### Admin catalog

The resources under `/api/admin` support `GET /resource`, `POST /resource`, `GET /resource/:id`, and `PUT /resource/:id`:

| Resource | Fields |
| --- | --- |
| `categories` | `name`, `slug`, optional `description` |
| `package-sizes` | `name`, `weight_grams` |
| `products` | `category_id`, `name`, `slug`, optional `description` and managed `image_url` |
| `product-variants` | `product_id`, `package_size_id`, `price` as a decimal string, e.g. `"450.00"` |
| `suppliers` | `name`, optional `phone`, `email`, and `materials` |

New entries are active by default. For `PUT`, send the complete set of fields and `is_active`; set it to `false` to archive an entry. A variant's product and package size are fixed after creation. Stock starts at zero and is changed through inventory adjustments.

To change stock, send a UUID `Idempotency-Key` on `POST /api/admin/inventory-adjustments` with:

```json
{"product_variant_id":"<variant-uuid>","quantity":10,"adjustment_type":"RESTOCK","reason":"New delivery"}
```

`RESTOCK` takes a positive quantity, `DAMAGED` and `EXPIRED` take negative quantities, and `ADJUSTMENT` accepts either direction. Stock cannot fall below zero. A retry with the same key and adjustment returns the original audit entry without applying the change again.

### Product photos

In `/staff` → **Products**, an admin can add or replace a photo when saving a product. Go accepts JPEG and PNG files up to 5 MB, with width and height at most 4096 pixels.

For API clients, `POST /api/admin/product-photos` accepts a multipart file in the `photo` field and returns `201` with `data.image_url`. Use that value when creating or updating the product. An update that omits `image_url` retains the current photo; `"image_url": null` removes it from the product. The returned `/api/product-photos/...` path is public and serves the image through the same origin as the storefront. Existing external links are omitted from catalog responses. If a product has no managed photo, the storefront uses a bundled photo or a placeholder.

Go keeps the files in `PRODUCT_PHOTO_DIR` from `backend/.env`, defaulting to `var/product-photos` relative to `backend/`. Replacing or clearing a photo updates the product's reference; the file remains available to other products using it. Keep this directory on persistent storage, back it up with PostgreSQL, and mount the same directory on each API replica if you run more than one.

## Tests

`go test ./...` compiles the project and runs the tests. To exercise the database-backed API, create a **fresh, disposable local PostgreSQL database** and run:

```powershell
$env:JAYARASA_TEST_DATABASE_URL = 'postgres://postgres:<password>@localhost:5432/jayarasa_test?sslmode=disable'
go test ./... -count=1
```

The test suite creates a stand-in for Supabase Auth and applies the SQL migrations. Use a fresh database for each run.
