package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jayarasa-backend/models"
)

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) FindOrCreateCustomer(ctx context.Context, id, email string) (*models.User, error) {
	user, err := r.findByID(ctx, id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return user, err
	}
	// Only the verified ID and email are accepted for self-provisioning.
	_, err = r.db.Exec(ctx, `
		INSERT INTO users (id, email, role) VALUES ($1, $2, 'CUSTOMER')
		ON CONFLICT (id) DO NOTHING
	`, id, email)
	if err != nil {
		return nil, fmt.Errorf("create customer profile: %w", err)
	}
	return r.findByID(ctx, id)
}

func (r *UserRepository) findByID(ctx context.Context, id string) (*models.User, error) {
	var user models.User
	err := r.db.QueryRow(ctx, `
		SELECT id, email, full_name, phone, role, created_at, updated_at
		FROM users WHERE id = $1
	`, id).Scan(&user.ID, &user.Email, &user.FullName, &user.Phone, &user.Role, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user profile: %w", err)
	}
	return &user, nil
}
