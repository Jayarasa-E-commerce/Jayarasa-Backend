package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"jayarasa-backend/models"
	"jayarasa-backend/services"
)

const userKey = "authenticated-user"
const SessionCookieName = "jayarasa_session"

type authenticator interface {
	Authenticate(context.Context, string) (*models.User, error)
	AuthenticateSession(context.Context, string) (*models.User, error)
}

func RequireUser(auth authenticator, appOrigin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		var user *models.User
		var err error
		authorization := c.GetHeader("Authorization")
		cookie, cookieErr := c.Cookie(SessionCookieName)
		usingCookie := authorization == "" && cookieErr == nil
		if usingCookie {
			if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && !hasOrigin(c, appOrigin) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Request origin does not match the storefront"})
				return
			}
			user, err = auth.AuthenticateSession(c.Request.Context(), cookie)
		} else {
			scheme, token, found := strings.Cut(authorization, " ")
			if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n,") {
				c.Header("WWW-Authenticate", "Bearer")
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Sign in is required"})
				return
			}
			user, err = auth.Authenticate(c.Request.Context(), token)
		}

		switch {
		case err == nil:
			// The storefront binds requests to the profile it displays. Another tab
			// can change the browser's cookie without changing that tab's UI yet.
			expected := c.Request.Header.Values("X-Account-ID")
			if usingCookie && len(expected) != 0 && (len(expected) != 1 || expected[0] != user.ID) {
				c.AbortWithStatusJSON(http.StatusPreconditionFailed, gin.H{"error": "Your signed-in account changed. Try again."})
				return
			}
			c.Set(userKey, user)
			c.Next()
		case errors.Is(err, services.ErrInvalidAccessToken):
			if !usingCookie {
				c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired access token"})
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired session"})
		case errors.Is(err, services.ErrAuthUnavailable), errors.Is(err, services.ErrAuthRateLimited):
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Authentication unavailable"})
		default:
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to load user profile"})
		}
	}
}

func RequireOrigin(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		if !hasOrigin(c, origin) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Request origin does not match the storefront"})
			return
		}
		c.Next()
	}
}

func hasOrigin(c *gin.Context, origin string) bool {
	values := c.Request.Header.Values("Origin")
	return len(values) == 1 && values[0] == origin
}

func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if CurrentUser(c).Role != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
			return
		}
		c.Next()
	}
}

func CurrentUser(c *gin.Context) *models.User {
	return c.MustGet(userKey).(*models.User)
}
