package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/middleware"
	"jayarasa-backend/services"
)

type AuthHandler struct {
	auth      *services.AuthService
	appOrigin string
}

func NewAuthHandler(auth *services.AuthService, appOrigin string) *AuthHandler {
	return &AuthHandler{auth: auth, appOrigin: appOrigin}
}

func (h *AuthHandler) SignUp(c *gin.Context) {
	var input struct {
		Email    string `json:"email" binding:"required,max=254,email"`
		Password string `json:"password" binding:"required,min=6,max=1024"`
	}
	if !bindRequest(c, &input, "A valid email and a password of at least 6 characters are required") {
		return
	}
	err := h.auth.SignUp(c.Request.Context(), input.Email, input.Password, h.appOrigin+"/account/confirm")
	switch {
	case err == nil:
		c.JSON(http.StatusAccepted, gin.H{"data": gin.H{"message": "Check your email for a confirmation link, then sign in."}})
	case errors.Is(err, services.ErrWeakPassword):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Choose a stronger password and try again."})
	case errors.Is(err, services.ErrConfirmationEmailUnavailable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "A confirmation email could not be sent to that address. Try another email address."})
	case errors.Is(err, services.ErrAuthRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many account requests. Try again later."})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Account registration is temporarily unavailable."})
	}
}

func (h *AuthHandler) ConfirmEmail(c *gin.Context) {
	const invalidLink = "This confirmation link is invalid or expired. Create an account again to request a new link."
	var input struct {
		TokenHash string `json:"token_hash" binding:"required,max=512"`
	}
	if !bindRequest(c, &input, invalidLink) {
		return
	}
	hash := strings.TrimSpace(input.TokenHash)
	if hash == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": invalidLink})
		return
	}
	err := h.auth.ConfirmEmail(c.Request.Context(), hash)
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, services.ErrInvalidConfirmation):
		c.JSON(http.StatusBadRequest, gin.H{"error": invalidLink})
	case errors.Is(err, services.ErrAuthRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many confirmation requests. Try again later."})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Email confirmation is temporarily unavailable. Try again later."})
	}
}

func (h *AuthHandler) SignIn(c *gin.Context) {
	var input struct {
		Email    string `json:"email" binding:"required,max=254"`
		Password string `json:"password" binding:"required,max=1024"`
	}
	if !bindRequest(c, &input, "Email and password are required") {
		return
	}
	email := strings.TrimSpace(input.Email)
	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Email and password are required"})
		return
	}
	user, session, err := h.auth.SignIn(c.Request.Context(), email, input.Password)
	switch {
	case err == nil:
		h.setSession(c, session, int(services.SessionLifetime/time.Second))
		c.JSON(http.StatusOK, gin.H{"data": user})
	case errors.Is(err, services.ErrInvalidAccessToken):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid email or password, or email is not confirmed"})
	case errors.Is(err, services.ErrAuthRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many sign-in attempts. Try again later."})
	case errors.Is(err, services.ErrAuthUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Authentication unavailable"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Sign-in failed"})
	}
}

func (h *AuthHandler) SignOut(c *gin.Context) {
	session, _ := c.Cookie(middleware.SessionCookieName)
	if err := h.auth.SignOut(c.Request.Context(), session); err != nil {
		if errors.Is(err, services.ErrAuthUnavailable) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Authentication unavailable"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Sign-out failed"})
		}
		return
	}
	h.setSession(c, "", -1)
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) setSession(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.SessionCookieName, value, maxAge, "/api", "", strings.HasPrefix(h.appOrigin, "https://"), true)
}
