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

func TestSignUpRequestsEmailConfirmation(t *testing.T) {
	api := registrationTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var credentials struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if r.URL.Path != "/auth/v1/signup" || r.URL.Query().Get("redirect_to") != testAppOrigin+"/account/confirm" ||
			json.NewDecoder(r.Body).Decode(&credentials) != nil || credentials.Email != "new-customer@example.test" || credentials.Password != "new-customer-password" {
			t.Error("sign-up should send the credentials and storefront confirmation URL to Supabase")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"id":"test-provider-identity","email":"new-customer@example.test"}`))
	})

	res := browserRequest(t, api, "POST", "/api/auth/signup", testAppOrigin, signupBody, nil, http.StatusAccepted)
	if len(res.Result().Cookies()) != 0 || strings.Contains(res.Body.String(), "test-provider-identity") {
		t.Fatal("registration must not start a session or expose the provider response")
	}
	if notice, ok := responseData(t, res)["message"].(string); !ok || !strings.Contains(notice, "confirmation link") {
		t.Fatal("registration should tell the customer to check their email")
	}
}

func TestConfirmEmailConsumesTheLinkWithoutStartingASession(t *testing.T) {
	var used atomic.Bool
	api := registrationTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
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

func TestSignUpHandlesDuplicateAndUndeliverableEmails(t *testing.T) {
	api := registrationTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Email string `json:"email"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch input.Email {
		case "new-customer@example.test":
			w.WriteHeader(http.StatusOK)
		case "registered@example.test":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"code":"user_already_exists"}`))
		case "unavailable@example.test":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error_code":"email_address_not_authorized","msg":"provider details"}`))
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
	undeliverable := browserRequest(t, api, "POST", path, testAppOrigin, `{"email":"unavailable@example.test","password":"new-customer-password"}`, nil, http.StatusUnprocessableEntity)
	if !strings.Contains(undeliverable.Body.String(), "email could not be sent") || strings.Contains(undeliverable.Body.String(), "provider details") {
		t.Fatal("an undeliverable confirmation should give useful feedback without returning provider details")
	}
}

func registrationTestAPI(t *testing.T, provider http.HandlerFunc) http.Handler {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("apikey") != "test-public-key" {
			t.Error("expected a POST using the configured publishable key")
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
	})
	if err != nil {
		t.Fatal(err)
	}
	return api
}
