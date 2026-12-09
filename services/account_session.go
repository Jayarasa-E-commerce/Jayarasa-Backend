package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

const (
	SessionLifetime = 7 * 24 * time.Hour
	refreshLeadTime = 30 * time.Second
)

func (s *AuthService) SignIn(ctx context.Context, email, password string) (*models.User, string, error) {
	if s.sessions == nil {
		return nil, "", ErrAuthUnavailable
	}
	credentials := map[string]string{"email": email, "password": password}
	tokens, err := s.tokenGrant(ctx, "password", credentials)
	var expectedID uuid.UUID
	if errors.Is(err, ErrEmailNotConfirmed) && s.secretKey != "" {
		tokens, expectedID, err = s.finishPendingSignIn(ctx, credentials)
	}
	if err != nil {
		return nil, "", err
	}
	user, err := s.authenticate(ctx, tokens.AccessToken, expectedID)
	if err != nil {
		return nil, "", err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, "", err
	}
	hash := sha256.Sum256(secret[:])
	if err := s.sessions.Create(ctx, hash[:], user.ID, time.Now().Add(SessionLifetime), tokens); err != nil {
		return nil, "", err
	}
	return user, base64.RawURLEncoding.EncodeToString(secret[:]), nil
}

func (s *AuthService) finishPendingSignIn(ctx context.Context, credentials map[string]string) (repositories.SessionTokens, uuid.UUID, error) {
	email := credentials["email"]
	id, err := s.users.PendingCustomerID(ctx, email)
	if err != nil {
		return repositories.SessionTokens{}, uuid.Nil, ErrAuthUnavailable
	}
	if id == uuid.Nil {
		return repositories.SessionTokens{}, uuid.Nil, ErrEmailNotConfirmed
	}

	// Supabase returns email_not_confirmed after checking the password.
	// Verify again with the pending user's ID identified before any update.
	tokens, err := s.tokenGrant(ctx, "password", credentials)
	if !errors.Is(err, ErrEmailNotConfirmed) {
		return tokens, id, err
	}
	currentID, err := s.users.PendingCustomerID(ctx, email)
	if err != nil {
		return tokens, id, ErrAuthUnavailable
	}
	if currentID == id {
		if err := s.confirmPendingCustomer(ctx, id); err != nil {
			return tokens, id, err
		}
	}
	// A password grant must still succeed before issuing the browser session.
	tokens, err = s.tokenGrant(ctx, "password", credentials)
	return tokens, id, err
}

func (s *AuthService) confirmPendingCustomer(ctx context.Context, id uuid.UUID) error {
	res, err := s.adminUserRequest(ctx, http.MethodPut, "/admin/users/"+id.String(), map[string]any{"email_confirm": true})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusTooManyRequests:
		return ErrAuthRateLimited
	case http.StatusNotFound:
		return ErrInvalidAccessToken
	default:
		return ErrAuthUnavailable
	}
}

func (s *AuthService) AuthenticateSession(ctx context.Context, cookie string) (*models.User, error) {
	hash, ok := sessionHash(cookie)
	if !ok {
		return nil, ErrInvalidAccessToken
	}
	if s.sessions == nil {
		return nil, ErrAuthUnavailable
	}
	session, err := s.sessions.Find(ctx, hash[:])
	if err == nil && refreshDue(session.Tokens) {
		// A reload can cancel the request after Supabase has rotated the token.
		// Finish persisting the new token pair even if that request disappears.
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		session, err = s.sessions.Renew(refreshCtx, hash[:], func(tokens repositories.SessionTokens) (*repositories.SessionTokens, error) {
			if !refreshDue(tokens) {
				return nil, nil
			}
			renewed, err := s.tokenGrant(refreshCtx, "refresh_token", map[string]string{"refresh_token": tokens.RefreshToken})
			return &renewed, err
		})
	}
	if errors.Is(err, repositories.ErrNotFound) {
		return nil, ErrInvalidAccessToken
	}
	if err != nil {
		return nil, err
	}
	user, err := s.Authenticate(ctx, session.Tokens.AccessToken)
	if err != nil {
		return nil, err
	}
	if user.ID != session.UserID {
		return nil, ErrInvalidAccessToken
	}
	return user, nil
}

func refreshDue(tokens repositories.SessionTokens) bool {
	return time.Until(tokens.AccessExpiresAt) <= refreshLeadTime
}

func (s *AuthService) SignOut(ctx context.Context, cookie string) error {
	hash, ok := sessionHash(cookie)
	if !ok {
		return nil
	}
	if s.sessions == nil {
		return ErrAuthUnavailable
	}
	return s.sessions.Delete(ctx, hash[:])
}

func sessionHash(cookie string) ([sha256.Size]byte, bool) {
	if len(cookie) != base64.RawURLEncoding.EncodedLen(32) {
		return [sha256.Size]byte{}, false
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(cookie)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(secret), true
}
