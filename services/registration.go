package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrWeakPassword        = errors.New("password does not meet the registration policy")
	ErrInvalidConfirmation = errors.New("invalid or expired email confirmation")
)

func (s *AuthService) SignUp(ctx context.Context, email, password string) error {
	res, err := s.requestSignup(ctx, email, password)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated:
		if s.secretKey != "" {
			var identity providerIdentity
			if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&identity); err != nil ||
				identity.ID == uuid.Nil || identity.EmailConfirmedAt == nil || !strings.EqualFold(identity.Email, email) {
				return ErrAuthUnavailable
			}
			return nil
		}
		var signup struct {
			AccessToken string `json:"access_token"`
		}
		// A response with only an identity still requires confirmation. The
		// storefront session is created separately by the password grant.
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&signup); err != nil || signup.AccessToken == "" {
			return ErrAuthUnavailable
		}
		return nil
	case http.StatusTooManyRequests:
		return ErrAuthRateLimited
	case http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
		switch providerErrorCode(res.Body) {
		case "user_already_exists", "email_exists":
			// Use the same response for a registered address as for a new signup.
			return nil
		case "weak_password":
			return ErrWeakPassword
		}
	}
	return ErrAuthUnavailable
}

func (s *AuthService) requestSignup(ctx context.Context, email, password string) (*http.Response, error) {
	if s.secretKey != "" && !s.signupLimit.Allow() {
		return nil, ErrAuthRateLimited
	}
	// Check before signup so a misconfigured project does not send an email.
	res, err := s.providerRequest(ctx, http.MethodGet, "/settings", nil, "")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, ErrAuthRateLimited
	}
	if res.StatusCode != http.StatusOK {
		return nil, ErrAuthUnavailable
	}
	var settings struct {
		EmailAutoconfirm bool `json:"mailer_autoconfirm"`
		DisableSignup    bool `json:"disable_signup"`
		External         struct {
			Email bool `json:"email"`
		} `json:"external"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&settings); err != nil || settings.DisableSignup || !settings.External.Email {
		return nil, ErrAuthUnavailable
	}
	if s.secretKey != "" {
		return s.adminUserRequest(ctx, http.MethodPost, "/admin/users", map[string]any{
			"email": email, "password": password, "email_confirm": true,
		})
	}
	if !settings.EmailAutoconfirm {
		return nil, ErrAuthUnavailable
	}
	return s.providerPost(ctx, "/signup", map[string]string{"email": email, "password": password})
}

// ConfirmEmail accepts confirmation links issued before password-only signup.
func (s *AuthService) ConfirmEmail(ctx context.Context, tokenHash string) error {
	res, err := s.providerPost(ctx, "/verify", map[string]string{"token_hash": tokenHash, "type": "email"})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		// Supabase may send session credentials with this response. The customer
		// signs in separately through Go after their email is confirmed.
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return nil
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusGone, http.StatusUnprocessableEntity:
		return ErrInvalidConfirmation
	case http.StatusTooManyRequests:
		return ErrAuthRateLimited
	default:
		return ErrAuthUnavailable
	}
}
