package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

var (
	ErrWeakPassword                 = errors.New("password does not meet the registration policy")
	ErrConfirmationEmailUnavailable = errors.New("confirmation email could not be sent")
	ErrInvalidConfirmation          = errors.New("invalid or expired email confirmation")
)

func (s *AuthService) SignUp(ctx context.Context, email, password, confirmationURL string) error {
	query := url.Values{"redirect_to": {confirmationURL}}
	res, err := s.providerPost(ctx, "/signup?"+query.Encode(), map[string]string{"email": email, "password": password})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated:
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return nil
	case http.StatusTooManyRequests:
		return ErrAuthRateLimited
	case http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
		var response struct {
			Code      string `json:"code"`
			ErrorCode string `json:"error_code"`
		}
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&response); err != nil {
			return ErrAuthUnavailable
		}
		code := response.Code
		if code == "" {
			code = response.ErrorCode
		}
		switch code {
		case "user_already_exists", "email_exists":
			// Use the same response for a registered address as for a new signup.
			return nil
		case "weak_password":
			return ErrWeakPassword
		case "email_address_not_authorized":
			return ErrConfirmationEmailUnavailable
		}
	}
	return ErrAuthUnavailable
}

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
