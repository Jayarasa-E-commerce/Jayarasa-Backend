package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"jayarasa-backend/config"
)

const signupBody = `{"email":"new-customer@example.test","password":"new-customer-password"}`
const signupProviderResponse = `{"access_token":"test-signup-access","refresh_token":"test-signup-refresh"}`

func TestSignUpWithEmailAndPassword(t *testing.T) {
	api := registrationTestAPI(t, true, "", func(w http.ResponseWriter, r *http.Request) {
		var credentials struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if r.URL.Path != "/auth/v1/signup" || r.URL.RawQuery != "" ||
			json.NewDecoder(r.Body).Decode(&credentials) != nil || credentials.Email != "new-customer@example.test" || credentials.Password != "new-customer-password" {
			t.Error("sign-up should send just the credentials to Supabase")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(signupProviderResponse))
	})

	res := browserRequest(t, api, "POST", "/api/auth/signup", testAppOrigin, signupBody, nil, http.StatusAccepted)
	if len(res.Result().Cookies()) != 0 || strings.Contains(res.Body.String(), "test-signup-") {
		t.Fatal("registration must not start a session or expose provider tokens")
	}
	if notice, ok := responseData(t, res)["message"].(string); !ok || !strings.Contains(notice, "Sign in with your email and password") {
		t.Fatal("registration should direct the customer to sign in with their password")
	}
}

func TestSignUpWithoutEmailWhenConfirmationIsEnabled(t *testing.T) {
	const secret = "sb_secret_registration-test"
	api := registrationTestAPI(t, false, secret, func(w http.ResponseWriter, r *http.Request) {
		var input map[string]any
		if r.URL.Path != "/auth/v1/admin/users" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" ||
			json.NewDecoder(r.Body).Decode(&input) != nil || len(input) != 3 ||
			input["email"] != "new-customer@example.test" || input["password"] != "new-customer-password" || input["email_confirm"] != true {
			t.Error("backend signup should create only the email/password account through Supabase Auth")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"id":"10000000-0000-4000-8000-000000000011","email":"new-customer@example.test","email_confirmed_at":"2026-12-01T12:00:00Z"}`))
	})

	const body = `{"email":"new-customer@example.test","password":"new-customer-password","role":"ADMIN"}`
	res := browserRequest(t, api, "POST", "/api/auth/signup", testAppOrigin, body, nil, http.StatusAccepted)
	if len(res.Result().Cookies()) != 0 || strings.Contains(res.Body.String(), secret) {
		t.Fatal("signup must neither create a browser session nor expose the server key")
	}
}

func TestConfirmEmailConsumesTheLinkWithoutStartingASession(t *testing.T) {
	var used atomic.Bool
	api := registrationTestAPI(t, false, "", func(w http.ResponseWriter, r *http.Request) {
		var confirmation struct {
			TokenHash string `json:"token_hash"`
			Type      string `json:"type"`
		}
		if r.URL.Path != "/auth/v1/verify" || json.NewDecoder(r.Body).Decode(&confirmation) != nil || confirmation.Type != "email" {
			t.Error("Go should verify the link as an email confirmation")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if confirmation.TokenHash != "emailed-test-token" || !used.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error_code":"otp_expired","msg":"provider details"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"test-confirm-access","refresh_token":"test-confirm-refresh"}`))
	})
	const confirmation = `{"token_hash":"emailed-test-token","type":"recovery"}`
	browserRequest(t, api, "POST", "/api/auth/confirm", "https://other.example.test", confirmation, nil, http.StatusForbidden)
	res := browserRequest(t, api, "POST", "/api/auth/confirm", testAppOrigin, confirmation, nil, http.StatusNoContent)
	if len(res.Result().Cookies()) != 0 || res.Body.Len() != 0 {
		t.Fatal("email confirmation must not grant a browser session or return provider credentials")
	}
	reused := browserRequest(t, api, "POST", "/api/auth/confirm", testAppOrigin, confirmation, nil, http.StatusBadRequest)
	if !strings.Contains(reused.Body.String(), "expired") || strings.Contains(reused.Body.String(), "provider details") {
		t.Fatal("the storefront should get a safe, actionable error when a link has expired or been used")
	}
}

func TestSignUpHandlesDuplicateAddressesAndProviderErrors(t *testing.T) {
	api := registrationTestAPI(t, true, "", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Email string `json:"email"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch input.Email {
		case "new-customer@example.test":
			_, _ = w.Write([]byte(signupProviderResponse))
		case "registered@example.test":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"code":"user_already_exists"}`))
		case "weak-password@example.test":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":400,"error_code":"weak_password","msg":"provider details"}`))
		case "pending@example.test":
			_, _ = w.Write([]byte(`{"email":"pending@example.test","email_confirmed_at":null}`))
		case "limited@example.test":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			t.Error("invalid or cross-origin sign-up should be rejected before calling Supabase")
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	path := "/api/auth/signup"
	browserRequest(t, api, "POST", path, "https://other.example.test", signupBody, nil, http.StatusForbidden)
	browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"not-an-address","password":"short"}`, nil, http.StatusBadRequest)
	created := browserRequest(t, api, "POST", path, testAppOrigin, signupBody, nil, http.StatusAccepted)
	duplicate := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"registered@example.test","password":"new-customer-password"}`, nil, http.StatusAccepted)
	if created.Body.String() != duplicate.Body.String() {
		t.Fatal("sign-up must not disclose which email addresses are already registered")
	}
	weak := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"weak-password@example.test","password":"new-customer-password"}`, nil, http.StatusUnprocessableEntity)
	if !strings.Contains(weak.Body.String(), "stronger password") || strings.Contains(weak.Body.String(), "provider details") {
		t.Fatal("password policy errors should give useful feedback without returning provider details")
	}
	browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"pending@example.test","password":"new-customer-password"}`, nil, http.StatusServiceUnavailable)
	browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"limited@example.test","password":"new-customer-password"}`, nil, http.StatusTooManyRequests)
}

func TestSignUpDoesNotSendEmailWhenProviderRequiresConfirmation(t *testing.T) {
	api := registrationTestAPI(t, false, "", func(w http.ResponseWriter, r *http.Request) {
		t.Error("Go must not call signup on a provider configured to send confirmation email")
		w.WriteHeader(http.StatusInternalServerError)
	})
	browserRequest(t, api, "POST", "/api/auth/signup", testAppOrigin, signupBody, nil, http.StatusServiceUnavailable)
}

func registrationTestAPI(t *testing.T, autoconfirm bool, secret string, provider http.HandlerFunc) http.Handler {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "test-public-key"
		if r.URL.Path == "/auth/v1/admin/users" && secret != "" {
			key = secret
		}
		if r.Header.Get("apikey") != key {
			t.Error("requests to Supabase must use the key appropriate to the endpoint")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/auth/v1/settings" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mailer_autoconfirm": autoconfirm,
				"external":           map[string]bool{"email": true},
			})
			return
		}
		if r.Method != http.MethodPost {
			t.Error("unexpected request to Supabase")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		provider(w, r)
	}))
	t.Cleanup(upstream.Close)
	api, err := newRouter(nil, &config.Config{
		AppOrigin:              testAppOrigin,
		SupabaseURL:            upstream.URL,
		SupabasePublishableKey: "test-public-key",
		SupabaseSecretKey:      secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	return api
}
