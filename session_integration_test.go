package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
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
	worker.request(t, "PATCH", "/api/worker/orders/"+id+"/status", `{"status":"PROCESSING"}`, http.StatusOK)
	tracked := responseData(t, customer.request(t, "GET", "/api/orders/"+id, "", http.StatusOK))
	if tracked["status"] != "PROCESSING" {
		t.Fatalf("customer could not see the worker's update: %v", tracked)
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
		switch input.Email {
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
