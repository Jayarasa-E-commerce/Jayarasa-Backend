package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"jayarasa-backend/config"
)

const testAppOrigin = "https://shop.example.test"
const testSessionPassword = "store-test-password"
const testSignIn = `{"email":"customer@example.com","password":"` + testSessionPassword + `"}`
const testSessionAccessToken = "test-session-access"
const testSessionRefreshToken = "test-session-refresh"
const testShortAccessToken = "test-short-access"
const testShortRefreshToken = "test-short-refresh"
const testRenewedAccessToken = "test-renewed-access"

type testSessionProvider struct {
	shortTokenExpired atomic.Bool
	shortTokenRotated atomic.Bool
	pendingConfirmed  atomic.Bool
}

func testAccountSession(t *testing.T, api http.Handler) {
	t.Helper()
	browserRequest(t, api, "POST", "/api/auth/signin", "https://other.example.test", testSignIn, nil, 403)
	denied := browserRequest(t, api, "POST", "/api/auth/signin", testAppOrigin, `{"email":"customer@example.com","password":"wrong"}`, nil, 401)
	if len(denied.Result().Cookies()) != 0 {
		t.Fatal("invalid credentials must not issue a session cookie")
	}
	login := browserRequest(t, api, "POST", "/api/auth/signin", testAppOrigin, testSignIn, nil, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("sign-in must set one secure, HTTP-only, same-site session cookie")
	}
	for _, token := range []string{testSessionAccessToken, testSessionRefreshToken} {
		if strings.Contains(login.Body.String(), token) || strings.Contains(login.Header().Get("Set-Cookie"), token) {
			t.Fatal("sign-in must keep provider tokens on the server")
		}
	}
	profile := responseData(t, browserRequest(t, api, "GET", "/api/me", "", "", cookies[0], 200))
	if profile["id"] != customerID || profile["email"] != "customer@example.com" || profile["role"] != "CUSTOMER" {
		t.Fatalf("unexpected restored customer profile: %v", profile)
	}
	browserRequest(t, api, "POST", "/api/cart/items", "https://other.example.test", `{}`, cookies[0], 403)
	browserRequest(t, api, "POST", "/api/cart/items", testAppOrigin, `{}`, cookies[0], 400)
	browserRequest(t, api, "POST", "/api/cart/items", testAppOrigin, `{}`, cookies[0], 412, http.Header{"X-Account-Id": {otherID}})
	worker := responseData(t, browserRequest(t, api, "GET", "/api/me", "", "", cookies[0], 200, http.Header{"Authorization": {"Bearer worker"}}))
	if worker["id"] != workerID {
		t.Fatal("an explicit bearer credential should select its account regardless of browser cookies")
	}
}

func testPendingCustomerSignIn(t *testing.T, api http.Handler, provider *testSessionProvider) {
	t.Helper()
	const path = "/api/auth/signin"
	wrong := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"pending@example.com","password":"wrong"}`, nil, http.StatusUnauthorized)
	if provider.pendingConfirmed.Load() || len(wrong.Result().Cookies()) != 0 {
		t.Fatal("a wrong password must neither activate a pending account nor issue a cookie")
	}
	login := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"Pending@Example.com","password":"`+testSessionPassword+`"}`, nil, http.StatusOK)
	cookies := login.Result().Cookies()
	if !provider.pendingConfirmed.Load() || len(cookies) != 1 || !cookies[0].HttpOnly || responseData(t, login)["id"] != pendingID {
		t.Fatal("pending signup should keep the same user ID and receive a session after password verification")
	}
	profile := responseData(t, browserRequest(t, api, "GET", "/api/me", "", "", cookies[0], http.StatusOK))
	if profile["id"] != pendingID || profile["role"] != "CUSTOMER" {
		t.Fatalf("unexpected customer profile after sign-in: %v", profile)
	}
}

func TestSignInSeparatesPendingAccountFromInvalidCredentials(t *testing.T) {
	authProvider := &testSessionProvider{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/v1/token" || r.URL.Query().Get("grant_type") != "password" {
			t.Error("blocked sign-in should only attempt the Supabase password grant")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		authProvider.tokenGrant(w, r)
	}))
	t.Cleanup(provider.Close)
	api, err := newRouter(nil, &config.Config{
		AppOrigin:              testAppOrigin,
		SupabaseURL:            provider.URL,
		SupabasePublishableKey: "test-public-key",
		SessionEncryptionKey:   make([]byte, 32),
	})
	if err != nil {
		t.Fatal(err)
	}

	const path = "/api/auth/signin"
	wrong := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"pending@example.com","password":"wrong"}`, nil, http.StatusUnauthorized)
	if !strings.Contains(wrong.Body.String(), "Invalid email or password") || len(wrong.Result().Cookies()) != 0 {
		t.Fatalf("wrong passwords should produce the generic credentials error and no session: %s", wrong.Body)
	}
	pending := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"pending@example.com","password":"`+testSessionPassword+`"}`, nil, http.StatusUnauthorized)
	if !strings.Contains(pending.Body.String(), "Account setup is incomplete") || strings.Contains(pending.Body.String(), "provider details") || len(pending.Result().Cookies()) != 0 {
		t.Fatalf("a pending account with a correct password should get an account setup message and no session: %s", pending.Body)
	}
	browserRequest(t, api, "GET", "/api/me", "", "", nil, http.StatusUnauthorized)
}

func testSessionRenewal(t *testing.T, api http.Handler, authProvider *testSessionProvider) {
	t.Helper()
	login := browserRequest(t, api, "POST", "/api/auth/signin", testAppOrigin, `{"email":"other@example.com","password":"`+testSessionPassword+`"}`, nil, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("sign-in did not set a session cookie")
	}
	authProvider.shortTokenExpired.Store(true)
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			responses <- serveBrowserRequest(api, "GET", "/api/me", "", "", cookies[0])
		}()
	}
	close(start)
	for range 2 {
		res := <-responses
		if res.Code != 200 || responseData(t, res)["id"] != otherID {
			t.Fatalf("the same cookie should restore the account after the provider rotates tokens: %d %s", res.Code, res.Body)
		}
	}
	browserRequest(t, api, "GET", "/api/me", "", "", cookies[0], 200)
}

func testSignOut(t *testing.T, api http.Handler) {
	t.Helper()
	login := browserRequest(t, api, "POST", "/api/auth/signin", testAppOrigin, testSignIn, nil, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("sign-in did not set a session cookie")
	}
	cookie := cookies[0]
	browserRequest(t, api, "POST", "/api/auth/signout", "https://other.example.test", "", cookie, 403)
	browserRequest(t, api, "GET", "/api/me", "", "", cookie, 200)
	logout := browserRequest(t, api, "POST", "/api/auth/signout", testAppOrigin, "", cookie, 204)
	cleared := logout.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != cookie.Name || cleared[0].Path != cookie.Path || cleared[0].MaxAge >= 0 {
		t.Fatal("sign-out must expire the session cookie on the same path")
	}
	browserRequest(t, api, "GET", "/api/me", "", "", cookie, 401)
	// Retrying sign-out is safe, including when the browser has already cleared the cookie.
	browserRequest(t, api, "POST", "/api/auth/signout", testAppOrigin, "", nil, 204)
}

func testProfileEditing(t *testing.T, api http.Handler) {
	t.Helper()
	const path = "/api/me"
	const address = "10 Test Street\nColombo"
	input := fmt.Sprintf(`{"full_name":" Test Customer ","phone":"(077) 123-4567","delivery_address":%q,"id":%q,"role":"ADMIN","email":"worker@example.com"}`, " "+address+" ", workerID)
	customer := signInStorefront(t, api, "customer@example.com", customerID)
	before := responseData(t, customer.request(t, "GET", path, "", http.StatusOK))
	if before["delivery_address"] != nil {
		t.Fatalf("an existing profile should have no saved address yet: %v", before)
	}
	browserRequest(t, api, "PATCH", path, testAppOrigin, input, nil, http.StatusUnauthorized)
	browserRequest(t, api, "PATCH", path, "https://other.example.test", input, customer.cookie, http.StatusForbidden)
	browserRequest(t, api, "PATCH", path, testAppOrigin, input, customer.cookie, http.StatusPreconditionFailed, http.Header{"X-Account-Id": {workerID}})
	customer.request(t, "PATCH", path, `{}`, http.StatusBadRequest)
	customer.request(t, "PATCH", path, `{"phone":"invalid","full_name":"Invalid change"}`, http.StatusBadRequest)
	customer.request(t, "PATCH", path, fmt.Sprintf(`{"delivery_address":%q}`, strings.Repeat("a", 1001)), http.StatusBadRequest)
	unchanged := responseData(t, customer.request(t, "GET", path, "", http.StatusOK))
	if unchanged["full_name"] != before["full_name"] || unchanged["updated_at"] != before["updated_at"] {
		t.Fatalf("rejected profile updates should leave the profile unchanged: %v", unchanged)
	}

	saved := customer.request(t, "PATCH", path, input, http.StatusOK)
	if saved.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("a saved profile should not be cached")
	}
	for _, res := range []*httptest.ResponseRecorder{saved, customer.request(t, "GET", path, "", http.StatusOK)} {
		profile := responseData(t, res)
		if profile["id"] != customerID || profile["role"] != "CUSTOMER" || profile["email"] != "customer@example.com" ||
			profile["full_name"] != "Test Customer" || profile["phone"] != "+94771234567" || profile["delivery_address"] != address {
			t.Fatalf("unexpected profile after saving: %v", profile)
		}
	}
	worker := responseData(t, request(t, api, "GET", path, "worker", "", http.StatusOK))
	if worker["full_name"] != "Packing Worker" || worker["delivery_address"] != nil {
		t.Fatalf("the worker profile should be unchanged: %v", worker)
	}
	cleared := responseData(t, customer.request(t, "PATCH", path, `{"delivery_address":" "}`, http.StatusOK))
	if cleared["delivery_address"] != nil || cleared["full_name"] != "Test Customer" || cleared["phone"] != "+94771234567" {
		t.Fatalf("clearing the address should keep omitted fields: %v", cleared)
	}
}

func testStorefrontSessionWorkflow(t *testing.T, api http.Handler) {
	t.Helper()
	customer := signInStorefront(t, api, "customer@example.com", customerID)
	worker := signInStorefront(t, api, "worker@example.com", workerID)
	admin := signInStorefront(t, api, "admin@example.com", adminID)

	customer.request(t, "POST", "/api/cart/items", fmt.Sprintf(`{"product_variant_id":%q,"quantity":1}`, variantID), http.StatusOK)
	const delivery = `{"customer_name":"Test Customer","phone":"077 123 4567","delivery_address":"10 Test Street, Colombo"}`
	order := responseData(t, customer.request(t, "POST", "/api/orders", delivery, http.StatusCreated, http.Header{"Idempotency-Key": {"60000000-0000-4000-8000-000000000031"}}))
	if order["status"] != "PENDING" || order["total"] != "450.00" {
		t.Fatalf("unexpected checkout with a browser session: %v", order)
	}
	id := order["id"].(string)
	const tracking = "/api/orders/track"
	orderNumber := strings.ToLower(order["order_number"].(string))
	byNumber := tracking + "?reference=" + url.QueryEscape(" "+orderNumber+" ")
	byID := tracking + "?reference=" + id
	browserRequest(t, api, "GET", byNumber, "", "", nil, http.StatusUnauthorized)
	worker.request(t, "GET", byNumber, "", http.StatusForbidden)
	request(t, api, "GET", byNumber, "other", "", http.StatusNotFound)
	request(t, api, "GET", byID, "other", "", http.StatusNotFound)
	customer.request(t, "GET", tracking+"?reference=%20", "", http.StatusBadRequest)
	pending := responseData(t, customer.request(t, "GET", byNumber, "", http.StatusOK))
	if pending["id"] != id || pending["status"] != "PENDING" {
		t.Fatalf("customer could not track the new order by number: %v", pending)
	}
	updated := responseData(t, worker.request(t, "PATCH", "/api/worker/orders/"+id+"/status", `{"status":"PROCESSING"}`, http.StatusOK))
	for _, path := range []string{byNumber, byID} {
		tracked := responseData(t, customer.request(t, "GET", path, "", http.StatusOK))
		if tracked["id"] != id || tracked["status"] != "PROCESSING" || tracked["updated_at"] != updated["updated_at"] {
			t.Fatalf("customer could not see the worker's update: %v", tracked)
		}
	}

	variantPath := "/api/admin/product-variants/" + variantID
	before := responseData(t, admin.request(t, "GET", variantPath, "", http.StatusOK))["stock_quantity"].(float64)
	restock := fmt.Sprintf(`{"product_variant_id":%q,"quantity":1,"adjustment_type":"RESTOCK","reason":"Browser session workflow"}`, variantID)
	adjustment := responseData(t, admin.request(t, "POST", "/api/admin/inventory-adjustments", restock, http.StatusCreated, http.Header{"Idempotency-Key": {"60000000-0000-4000-8000-000000000032"}}))
	if adjustment["created_by"] != adminID || adjustment["quantity"] != float64(1) {
		t.Fatalf("stock adjustment was not attributed to the signed-in admin: %v", adjustment)
	}
	after := responseData(t, admin.request(t, "GET", variantPath, "", http.StatusOK))["stock_quantity"]
	if after != before+1 {
		t.Fatalf("restock did not change available quantity: before %v, after %v", before, after)
	}
}

type storefrontTestClient struct {
	api    http.Handler
	cookie *http.Cookie
	id     string
}

func signInStorefront(t *testing.T, api http.Handler, email, id string) storefrontTestClient {
	t.Helper()
	login := browserRequest(t, api, "POST", "/api/auth/signin", testAppOrigin, fmt.Sprintf(`{"email":%q,"password":%q}`, email, testSessionPassword), nil, http.StatusOK)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || responseData(t, login)["id"] != id {
		t.Fatalf("sign-in for %s did not establish the intended browser session", email)
	}
	return storefrontTestClient{api: api, cookie: cookies[0], id: id}
}

func (client storefrontTestClient) request(t *testing.T, method, path, body string, status int, headers ...http.Header) *httptest.ResponseRecorder {
	t.Helper()
	headers = append([]http.Header{{"X-Account-Id": {client.id}}}, headers...)
	return browserRequest(t, client.api, method, path, testAppOrigin, body, client.cookie, status, headers...)
}

func (p *testSessionProvider) tokenGrant(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		RefreshToken string `json:"refresh_token"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		http.Error(w, "invalid token request", http.StatusBadRequest)
		return
	}
	grant := r.URL.Query().Get("grant_type")
	var access, refresh string
	expiresIn := 3600
	switch {
	case grant == "password" && input.Password == testSessionPassword:
		switch strings.ToLower(input.Email) {
		case "pending@example.com":
			if !p.pendingConfirmed.Load() {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":400,"error_code":"email_not_confirmed","msg":"provider details"}`))
				return
			}
			access, refresh = "pending", "test-pending-refresh"
		case "customer@example.com":
			access, refresh = testSessionAccessToken, testSessionRefreshToken
		case "other@example.com":
			access, refresh, expiresIn = testShortAccessToken, testShortRefreshToken, 1
		case "worker@example.com":
			access, refresh = "worker", "test-worker-refresh"
		case "admin@example.com":
			access, refresh = "admin", "test-admin-refresh"
		}
	case grant == "refresh_token" && input.RefreshToken == testShortRefreshToken && p.shortTokenRotated.CompareAndSwap(false, true):
		access, refresh = testRenewedAccessToken, "test-renewed-refresh"
	}
	if access == "" {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": access, "refresh_token": refresh, "expires_in": expiresIn})
}

func (p *testSessionProvider) identity(token string) string {
	switch token {
	case testSessionAccessToken:
		return "customer"
	case testShortAccessToken:
		if !p.shortTokenExpired.Load() {
			return "other"
		}
	case testRenewedAccessToken:
		return "other"
	}
	return token
}

func browserRequest(t *testing.T, api http.Handler, method, path, origin, body string, cookie *http.Cookie, want int, extra ...http.Header) *httptest.ResponseRecorder {
	t.Helper()
	res := serveBrowserRequest(api, method, path, origin, body, cookie, extra...)
	if res.Code != want {
		t.Fatalf("%s %s: want %d, got %d: %s", method, path, want, res.Code, res.Body)
	}
	return res
}

func serveBrowserRequest(api http.Handler, method, path, origin, body string, cookie *http.Cookie, extra ...http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for _, headers := range extra {
		for name, values := range headers {
			for _, value := range values {
				req.Header.Add(name, value)
			}
		}
	}
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	return res
}
