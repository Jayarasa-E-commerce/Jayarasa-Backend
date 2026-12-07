package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/middleware"
	"jayarasa-backend/models"
	"jayarasa-backend/productphotos"
	"jayarasa-backend/services"
)

type storefrontTestSessions map[string]models.User

func (storefrontTestSessions) Authenticate(context.Context, string) (*models.User, error) {
	return nil, services.ErrInvalidAccessToken
}

func (sessions storefrontTestSessions) AuthenticateSession(_ context.Context, cookie string) (*models.User, error) {
	user, ok := sessions[cookie]
	if !ok {
		return nil, services.ErrInvalidAccessToken
	}
	return &user, nil
}

func TestStorefrontMutationsRequireRoleAndSession(t *testing.T) {
	sessions := storefrontTestSessions{
		"customer-session": {ID: customerID, Role: "CUSTOMER"},
		"worker-session":   {ID: workerID, Role: "WORKER"},
		"admin-session":    {ID: adminID, Role: "ADMIN"},
	}
	api := gin.New()
	registerProtectedRoutes(api.Group("/api"), middleware.RequireUser(sessions, testAppOrigin), nil, productphotos.NewStore(t.TempDir()))

	for _, operation := range []struct {
		name, method, path, body, role string
	}{
		{"add to cart", "POST", "/api/cart/items", `{}`, "CUSTOMER"},
		{"change cart quantity", "PATCH", "/api/cart/items/invalid", `{"quantity":2}`, "CUSTOMER"},
		{"remove from cart", "DELETE", "/api/cart/items/invalid", "", "CUSTOMER"},
		{"place order", "POST", "/api/orders", `{}`, "CUSTOMER"},
		{"advance fulfillment", "PATCH", "/api/worker/orders/" + customerID + "/status", `{"status":"CANCELLED"}`, "WORKER"},
		{"adjust inventory", "POST", "/api/admin/inventory-adjustments", `{}`, "ADMIN"},
	} {
		t.Run(operation.name, func(t *testing.T) {
			browserRequest(t, api, operation.method, operation.path, testAppOrigin, operation.body, nil, http.StatusUnauthorized)
			expired := &http.Cookie{Name: middleware.SessionCookieName, Value: "expired-session"}
			browserRequest(t, api, operation.method, operation.path, testAppOrigin, operation.body, expired, http.StatusUnauthorized)
			for value, user := range sessions {
				cookie := &http.Cookie{Name: middleware.SessionCookieName, Value: value}
				if user.Role != operation.role {
					browserRequest(t, api, operation.method, operation.path, testAppOrigin, operation.body, cookie, http.StatusForbidden)
					continue
				}
				header := http.Header{"X-Account-Id": {user.ID}}
				browserRequest(t, api, operation.method, operation.path, "https://other.example.test", operation.body, cookie, http.StatusForbidden, header)
				browserRequest(t, api, operation.method, operation.path, testAppOrigin, operation.body, cookie, http.StatusPreconditionFailed, http.Header{"X-Account-Id": {otherID}})
				// A valid session reaches the real handler; invalid input stops it before any database write.
				browserRequest(t, api, operation.method, operation.path, testAppOrigin, operation.body, cookie, http.StatusBadRequest, header)
			}
		})
	}
}
