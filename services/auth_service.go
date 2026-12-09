package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

var (
	ErrInvalidAccessToken = errors.New("invalid or expired access token")
	ErrEmailNotConfirmed  = errors.New("email not confirmed")
	ErrAuthUnavailable    = errors.New("authentication unavailable")
	ErrAuthRateLimited    = errors.New("too many account requests")
)

type AuthService struct {
	users       *repositories.UserRepository
	sessions    *repositories.SessionRepository
	url         string
	key         string
	secretKey   string
	client      *http.Client
	signupLimit *rate.Limiter
}

func NewAuthService(users *repositories.UserRepository, sessions *repositories.SessionRepository, projectURL, publishableKey, secretKey string) *AuthService {
	return &AuthService{
		users:     users,
		sessions:  sessions,
		url:       projectURL,
		key:       publishableKey,
		secretKey: secretKey,
		client: &http.Client{
			Timeout:       5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		// Server-side user creation does not have the public signup rate limit.
		signupLimit: rate.NewLimiter(rate.Every(10*time.Second), 30),
	}
}

type providerIdentity struct {
	ID               uuid.UUID  `json:"id"`
	Email            string     `json:"email"`
	EmailConfirmedAt *time.Time `json:"email_confirmed_at"`
}

func (s *AuthService) Authenticate(ctx context.Context, token string) (*models.User, error) {
	return s.authenticate(ctx, token, uuid.Nil)
}

func (s *AuthService) authenticate(ctx context.Context, token string, expectedID uuid.UUID) (*models.User, error) {
	res, err := s.providerRequest(ctx, http.MethodGet, "/user", nil, token)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrInvalidAccessToken
	default:
		return nil, ErrAuthUnavailable
	}

	var identity providerIdentity
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&identity); err != nil {
		return nil, ErrAuthUnavailable
	}
	if identity.ID == uuid.Nil || identity.Email == "" || identity.EmailConfirmedAt == nil {
		return nil, ErrInvalidAccessToken
	}
	if expectedID != uuid.Nil && identity.ID != expectedID {
		return nil, ErrInvalidAccessToken
	}
	return s.users.FindOrCreateCustomer(ctx, identity.ID.String(), identity.Email)
}

func (s *AuthService) tokenGrant(ctx context.Context, grant string, fields map[string]string) (repositories.SessionTokens, error) {
	var tokens repositories.SessionTokens
	requestedAt := time.Now()
	res, err := s.providerPost(ctx, "/token?grant_type="+grant, fields)
	if err != nil {
		return tokens, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		if grant == "password" && res.StatusCode == http.StatusBadRequest && providerErrorCode(res.Body) == "email_not_confirmed" {
			return tokens, ErrEmailNotConfirmed
		}
		return tokens, ErrInvalidAccessToken
	case http.StatusTooManyRequests:
		return tokens, ErrAuthRateLimited
	default:
		return tokens, ErrAuthUnavailable
	}
	var pair struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		ExpiresAt    int64  `json:"expires_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&pair); err != nil ||
		pair.AccessToken == "" || pair.RefreshToken == "" || pair.ExpiresIn <= 0 || pair.ExpiresIn > (1<<63-1)/int64(time.Second) {
		return tokens, ErrAuthUnavailable
	}
	expiresAt := requestedAt.Add(time.Duration(pair.ExpiresIn) * time.Second)
	if absolute := time.Unix(pair.ExpiresAt, 0); pair.ExpiresAt > 0 && absolute.Before(expiresAt) {
		expiresAt = absolute
	}
	return repositories.SessionTokens{
		AccessToken:     pair.AccessToken,
		RefreshToken:    pair.RefreshToken,
		AccessExpiresAt: expiresAt,
	}, nil
}

func providerErrorCode(body io.Reader) string {
	var response struct {
		ErrorCode string `json:"error_code"`
		Code      any    `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<16)).Decode(&response); err != nil {
		return ""
	}
	if response.ErrorCode != "" {
		return response.ErrorCode
	}
	// Supabase uses either a legacy string error code or a numeric HTTP status here.
	code, _ := response.Code.(string)
	return code
}

func (s *AuthService) providerPost(ctx context.Context, path string, fields map[string]string) (*http.Response, error) {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return s.providerRequest(ctx, http.MethodPost, path, bytes.NewReader(encoded), "")
}

func (s *AuthService) providerRequest(ctx context.Context, method, path string, body io.Reader, token string) (*http.Response, error) {
	return s.authRequest(ctx, method, path, body, s.key, token)
}

func (s *AuthService) adminUserRequest(ctx context.Context, method, path string, fields map[string]any) (*http.Response, error) {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	var token string
	// The gateway supplies the bearer token for modern secret API keys.
	if !strings.HasPrefix(s.secretKey, "sb_secret_") {
		token = s.secretKey
	}
	return s.authRequest(ctx, method, path, bytes.NewReader(encoded), s.secretKey, token)
}

func (s *AuthService) authRequest(ctx context.Context, method, path string, body io.Reader, key, token string) (*http.Response, error) {
	if s.url == "" || key == "" {
		return nil, ErrAuthUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+"/auth/v1"+path, body)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	req.Header.Set("apikey", key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	return res, nil
}
