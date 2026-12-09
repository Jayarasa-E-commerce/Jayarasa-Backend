package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"jayarasa-backend/config"
)

const (
	customerID = "10000000-0000-4000-8000-000000000001"
	otherID    = "10000000-0000-4000-8000-000000000002"
	workerID   = "10000000-0000-4000-8000-000000000003"
	adminID    = "10000000-0000-4000-8000-000000000004"
	pendingID  = "10000000-0000-4000-8000-000000000005"
	variantID  = "20000000-0000-4000-8000-000000000001"
)

func TestCustomerAndWorkerAPI(t *testing.T) {
	db, api, authProvider := newTestAPI(t)

	t.Run("an existing customer can restore their account from a Go session cookie", func(t *testing.T) {
		testAccountSession(t, api)
	})
	t.Run("a pending customer can sign in with their original password", func(t *testing.T) {
		testPendingCustomerSignIn(t, api, authProvider)
	})
	t.Run("a session survives access token expiry and concurrent profile requests", func(t *testing.T) {
		testSessionRenewal(t, api, authProvider)
	})
	t.Run("sign-out invalidates the session even if the old cookie is sent again", func(t *testing.T) {
		testSignOut(t, api)
	})

	t.Run("profiles use verified identities and stored roles", func(t *testing.T) {
		request(t, api, "GET", "/api/me", "", "", 401)
		request(t, api, "GET", "/api/me", "expired", "", 401)
		request(t, api, "GET", "/api/me", "unconfirmed", "", 401)
		request(t, api, "GET", "/api/products", "", "", 200)

		for _, account := range []struct{ token, id, role string }{
			{"customer", customerID, "CUSTOMER"}, {"worker", workerID, "WORKER"}, {"admin", adminID, "ADMIN"},
		} {
			profile := responseData(t, request(t, api, "GET", "/api/me", account.token, "", 200))
			if profile["id"] != account.id || profile["role"] != account.role {
				t.Fatalf("wrong profile for %s: %v", account.token, profile)
			}
		}
	})
	t.Run("signed-in accounts update only their own profile details", func(t *testing.T) {
		testProfileEditing(t, api)
	})

	execFixture(t, db, `
		INSERT INTO categories (id, name, slug) VALUES ('30000000-0000-4000-8000-000000000001', 'Nuts', 'nuts');
		INSERT INTO package_sizes (id, name, weight_grams) VALUES ('40000000-0000-4000-8000-000000000001', '100g', 100);
		INSERT INTO products (id, category_id, name, slug) VALUES
			('50000000-0000-4000-8000-000000000001', '30000000-0000-4000-8000-000000000001', 'Cashews', 'cashews');
	`)
	execFixture(t, db, `INSERT INTO product_variants (id, product_id, package_size_id, price, stock_quantity) VALUES
		($1, '50000000-0000-4000-8000-000000000001', '40000000-0000-4000-8000-000000000001', 450.00, 5)`, variantID)

	t.Run("customers manage only their own cart and cannot request excess stock", func(t *testing.T) {
		request(t, api, "GET", "/api/cart", "worker", "", 403)
		empty := responseData(t, request(t, api, "GET", "/api/cart", "customer", "", 200))
		if len(empty["items"].([]any)) != 0 || empty["subtotal"] != "0.00" {
			t.Fatalf("unexpected empty cart: %v", empty)
		}
		body := fmt.Sprintf(`{"product_variant_id":%q,"quantity":2}`, variantID)
		item := responseData(t, request(t, api, "POST", "/api/cart/items", "customer", body, 200))
		path := "/api/cart/items/" + item["id"].(string)
		updated := responseData(t, request(t, api, "POST", "/api/cart/items", "customer", body, 200))
		if updated["id"] != item["id"] || updated["quantity"] != float64(4) {
			t.Fatalf("adding the same variant should grow one line: %v", updated)
		}
		request(t, api, "POST", "/api/cart/items", "customer", body, 409)
		request(t, api, "PATCH", path, "other", `{"quantity":1}`, 404)
		request(t, api, "DELETE", path, "other", "", 404)
		request(t, api, "PATCH", path, "customer", `{"quantity":2}`, 200)
		cart := responseData(t, request(t, api, "GET", "/api/cart", "customer", "", 200))
		if cart["subtotal"] != "900.00" || len(cart["items"].([]any)) != 1 {
			t.Fatalf("unexpected cart: %v", cart)
		}
		request(t, api, "DELETE", path, "customer", "", 204)
	})

	t.Run("checkout is atomic, repeatable, and visible only to the customer", func(t *testing.T) {
		const key = "60000000-0000-4000-8000-000000000001"
		const input = `{"customer_name":"Test Customer","phone":"077 123 4567","delivery_address":"10 Test Street, Colombo"}`
		body := fmt.Sprintf(`{"product_variant_id":%q,"quantity":3}`, variantID)
		request(t, api, "POST", "/api/cart/items", "customer", body, 200)
		request(t, api, "POST", "/api/cart/items", "other", body, 200)
		request(t, api, "POST", "/api/orders", "customer", input, 400)
		order := responseData(t, request(t, api, "POST", "/api/orders", "customer", input, 201, key))
		if order["total"] != "1350.00" || order["status"] != "PENDING" || len(order["items"].([]any)) != 1 {
			t.Fatalf("unexpected order: %v", order)
		}
		replayed := responseData(t, request(t, api, "POST", "/api/orders", "customer", input, 200, key))
		if replayed["id"] != order["id"] {
			t.Fatalf("checkout retry returned a different order: %v", replayed)
		}
		path := "/api/orders/" + order["id"].(string)
		request(t, api, "GET", path, "customer", "", 200)
		request(t, api, "GET", path, "other", "", 404)
		request(t, api, "GET", "/api/orders", "worker", "", 403)
		request(t, api, "POST", "/api/orders", "other", input, 409, key)
		otherCart := responseData(t, request(t, api, "GET", "/api/cart", "other", "", 200))
		if otherCart["subtotal"] != "1350.00" || otherCart["items"].([]any)[0].(map[string]any)["stock_quantity"] != float64(2) {
			t.Fatalf("insufficient stock should leave the second cart intact: %v", otherCart)
		}
		cart := responseData(t, request(t, api, "GET", "/api/cart", "customer", "", 200))
		if len(cart["items"].([]any)) != 0 {
			t.Fatalf("checkout should clear the first cart: %v", cart)
		}
		t.Run("staff fulfill the order and the customer sees the result", func(t *testing.T) {
			testFulfillment(t, api, order["id"].(string))
		})
	})
	t.Run("admins manage the catalog and retry stock changes safely", func(t *testing.T) {
		testAdminCatalog(t, api)
	})
	t.Run("concurrent cancellations restore stock once", func(t *testing.T) {
		testCancellation(t, db, api)
	})
	t.Run("storefront sessions place and fulfill orders and restock inventory", func(t *testing.T) {
		testStorefrontSessionWorkflow(t, api)
	})
}

func newTestAPI(t *testing.T) (*pgxpool.Pool, http.Handler, *testSessionProvider) {
	t.Helper()
	dsn := os.Getenv("JAYARASA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set JAYARASA_TEST_DATABASE_URL to a disposable, empty local PostgreSQL database")
	}
	dbConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil || (dbConfig.ConnConfig.Host != "127.0.0.1" && dbConfig.ConnConfig.Host != "localhost" && dbConfig.ConnConfig.Host != "::1") {
		t.Fatal("the integration test database must be local")
	}
	db, err := pgxpool.NewWithConfig(t.Context(), dbConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var empty bool
	err = db.QueryRow(t.Context(), `SELECT to_regnamespace('auth') IS NULL AND to_regclass('public.users') IS NULL`).Scan(&empty)
	if err != nil || !empty {
		t.Fatalf("a fresh disposable test database is required: %v", err)
	}
	execFixture(t, db, `
		CREATE SCHEMA auth;
		CREATE TABLE auth.users (
			id uuid PRIMARY KEY,
			instance_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
			email text,
			role text NOT NULL DEFAULT 'authenticated',
			email_confirmed_at timestamptz,
			encrypted_password text,
			invited_at timestamptz,
			deleted_at timestamptz,
			is_anonymous boolean NOT NULL DEFAULT false,
			is_sso_user boolean NOT NULL DEFAULT false,
			phone text,
			banned_until timestamptz
		);
		CREATE TABLE auth.identities (user_id uuid REFERENCES auth.users(id), provider text NOT NULL);
	`)
	migrations, err := filepath.Glob("migrations/*.sql")
	if err != nil || len(migrations) == 0 {
		t.Fatalf("could not find migrations: %v", err)
	}
	for _, path := range migrations {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(contents), "-- +goose Down")
		execFixture(t, db, up)
	}
	for _, id := range []string{customerID, otherID, workerID, adminID} {
		execFixture(t, db, `INSERT INTO auth.users (id) VALUES ($1)`, id)
	}
	execFixture(t, db, `INSERT INTO auth.users (id, email, encrypted_password) VALUES ($1, 'pending@example.com', 'provider-managed-hash')`, pendingID)
	execFixture(t, db, `INSERT INTO auth.identities (user_id, provider) VALUES ($1, 'email')`, pendingID)
	execFixture(t, db, `INSERT INTO users (id, email, full_name, role) VALUES ($1, 'worker@example.com', 'Packing Worker', 'WORKER')`, workerID)
	execFixture(t, db, `INSERT INTO users (id, email, full_name, role) VALUES ($1, 'admin@example.com', 'Store Admin', 'ADMIN')`, adminID)

	authProvider := &testSessionProvider{}
	const secret = "sb_secret_session-test"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/auth/v1/admin/users/"+pendingID {
			var fields map[string]any
			if r.Header.Get("apikey") != secret || json.NewDecoder(r.Body).Decode(&fields) != nil || len(fields) != 1 || fields["email_confirm"] != true {
				t.Error("pending sign-in must only enable the existing account through Supabase Auth")
				http.Error(w, "unexpected auth request", http.StatusBadRequest)
				return
			}
			if _, err := db.Exec(r.Context(), `UPDATE auth.users SET email_confirmed_at = now() WHERE id = $1`, pendingID); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			authProvider.pendingConfirmed.Store(true)
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Header.Get("apikey") != "test-public-key" {
			http.Error(w, "unexpected auth request", 500)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/auth/v1/token" {
			authProvider.tokenGrant(w, r)
			return
		}
		if r.Method != "GET" || r.URL.Path != "/auth/v1/user" {
			http.Error(w, "unexpected auth request", 500)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = authProvider.identity(token)
		ids := map[string]string{"customer": customerID, "other": otherID, "worker": workerID, "admin": adminID, "pending": pendingID, "unconfirmed": customerID}
		id := ids[token]
		if id == "" {
			http.Error(w, "invalid or expired token", 401)
			return
		}
		user := map[string]any{"id": id, "email": token + "@example.com", "user_metadata": map[string]string{"role": "ADMIN"}}
		if token != "unconfirmed" {
			user["email_confirmed_at"] = "2026-12-01T12:00:00Z"
		}
		_ = json.NewEncoder(w).Encode(user)
	}))
	t.Cleanup(provider.Close)
	api, err := newRouter(db, &config.Config{
		AppOrigin:              testAppOrigin,
		SupabaseURL:            provider.URL,
		SupabasePublishableKey: "test-public-key",
		SupabaseSecretKey:      secret,
		SessionEncryptionKey:   make([]byte, 32),
		ProductPhotoDir:        t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, api, authProvider
}

func execFixture(t *testing.T, db *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("seed database: %v", err)
	}
}

func request(t *testing.T, api http.Handler, method, path, token, body string, want int, key ...string) *httptest.ResponseRecorder {
	t.Helper()
	w := performRequest(api, method, path, token, body, key...)
	if w.Code != want {
		t.Fatalf("%s %s (%s): want %d, got %d: %s", method, path, token, want, w.Code, w.Body)
	}
	return w
}

func performRequest(api http.Handler, method, path, token, body string, key ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if len(key) > 0 {
		r.Header.Set("Idempotency-Key", key[0])
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}

func responseData(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope struct{ Data map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Data == nil {
		t.Fatal(fmt.Errorf("expected a data object, got %s: %v", w.Body, err))
	}
	return envelope.Data
}
