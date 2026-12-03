package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

var (
	ErrInvalidAccessToken = errors.New("invalid or expired access token")
	ErrAuthUnavailable    = errors.New("authentication unavailable")
)

type AuthService struct {
	users *repositories.UserRepository
	url   string
	key   string
	client *http.Client
}

func NewAuthService(users *repositories.UserRepository, projectURL, publishableKey string) *AuthService {
	return &AuthService{
		users: users,
		url:   projectURL,
		key:   publishableKey,
		client: &http.Client{
			Timeout:       5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (s *AuthService) Authenticate(ctx context.Context, token string) (*models.User, error) {
	if s.url == "" || s.key == "" {
		return nil, ErrAuthUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+"/auth/v1/user", nil)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	req.Header.Set("apikey", s.key)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := s.client.Do(req)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrInvalidAccessToken
	default:
		return nil, ErrAuthUnavailable
	}

	var identity struct {
		ID               uuid.UUID  `json:"id"`
		Email            string     `json:"email"`
		EmailConfirmedAt *time.Time `json:"email_confirmed_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&identity); err != nil {
		return nil, ErrAuthUnavailable
	}
	if identity.ID == uuid.Nil || identity.Email == "" || identity.EmailConfirmedAt == nil {
		return nil, ErrInvalidAccessToken
	}
	return s.users.FindOrCreateCustomer(ctx, identity.ID.String(), identity.Email)
}
