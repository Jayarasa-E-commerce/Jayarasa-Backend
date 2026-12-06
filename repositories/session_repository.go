package repositories

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SessionTokens struct {
	AccessToken     string
	RefreshToken    string
	AccessExpiresAt time.Time
}

type AccountSession struct {
	UserID string
	Tokens SessionTokens
}

type SessionRepository struct {
	db     *pgxpool.Pool
	cipher cipher.AEAD
}

func NewSessionRepository(db *pgxpool.Pool, key []byte) (*SessionRepository, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	sealed, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &SessionRepository{db: db, cipher: sealed}, nil
}

func (r *SessionRepository) Create(ctx context.Context, hash []byte, userID string, expiresAt time.Time, tokens SessionTokens) error {
	sealed, err := r.seal(hash, tokens)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		WITH expired AS (DELETE FROM account_sessions WHERE expires_at <= NOW())
		INSERT INTO account_sessions (id_hash, user_id, expires_at, encrypted_tokens) VALUES ($1, $2, $3, $4)
	`, hash, userID, expiresAt, sealed)
	return err
}

const activeAccountSession = `SELECT user_id, encrypted_tokens FROM account_sessions WHERE id_hash = $1 AND expires_at > NOW()`

func (r *SessionRepository) Find(ctx context.Context, hash []byte) (AccountSession, error) {
	return r.scan(r.db.QueryRow(ctx, activeAccountSession, hash), hash)
}

func (r *SessionRepository) Delete(ctx context.Context, hash []byte) error {
	_, err := r.db.Exec(ctx, `DELETE FROM account_sessions WHERE id_hash = $1`, hash)
	return err
}

// Renew locks the session so overlapping requests cannot spend the same refresh token.
func (r *SessionRepository) Renew(ctx context.Context, hash []byte, refresh func(SessionTokens) (*SessionTokens, error)) (AccountSession, error) {
	var session AccountSession
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		session, err = r.scan(tx.QueryRow(ctx, activeAccountSession+` FOR UPDATE`, hash), hash)
		if err != nil {
			return err
		}
		tokens, err := refresh(session.Tokens)
		if err != nil || tokens == nil {
			return err
		}
		sealed, err := r.seal(hash, *tokens)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE account_sessions SET encrypted_tokens = $2 WHERE id_hash = $1`, hash, sealed); err != nil {
			return err
		}
		session.Tokens = *tokens
		return nil
	})
	return session, err
}

func (r *SessionRepository) scan(row pgx.Row, hash []byte) (AccountSession, error) {
	var session AccountSession
	var sealed []byte
	if err := row.Scan(&session.UserID, &sealed); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return session, ErrNotFound
		}
		return session, err
	}
	decoded, err := r.cipher.Open(nil, nil, sealed, hash)
	if err != nil {
		return session, err
	}
	err = json.Unmarshal(decoded, &session.Tokens)
	return session, err
}

func (r *SessionRepository) seal(hash []byte, tokens SessionTokens) ([]byte, error) {
	encoded, err := json.Marshal(tokens)
	if err != nil {
		return nil, err
	}
	return r.cipher.Seal(nil, nil, encoded, hash), nil
}
