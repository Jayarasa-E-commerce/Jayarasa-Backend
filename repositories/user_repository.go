package repositories

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jayarasa-backend/models"
)

const userColumns = `id, email, full_name, phone, delivery_address, role, created_at, updated_at`

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

// PendingCustomerID looks up email/password signups eligible for password-only access.
func (r *UserRepository) PendingCustomerID(ctx context.Context, email string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT a.id
		FROM auth.users a
		LEFT JOIN public.users profile ON profile.id = a.id
		WHERE a.instance_id = '00000000-0000-0000-0000-000000000000'
		  AND lower(a.email) = $1 AND a.role = 'authenticated'
		  AND a.email_confirmed_at IS NULL AND nullif(a.encrypted_password, '') IS NOT NULL
		  AND a.invited_at IS NULL AND a.deleted_at IS NULL AND NOT a.is_anonymous AND NOT a.is_sso_user
		  AND nullif(a.phone, '') IS NULL AND (a.banned_until IS NULL OR a.banned_until <= now())
		  AND (profile.id IS NULL OR profile.role = 'CUSTOMER')
		  AND NOT EXISTS (
			SELECT 1 FROM auth.users other
			WHERE other.instance_id = a.instance_id AND lower(other.email) = $1
			  AND NOT other.is_sso_user AND other.id <> a.id
		  )
		  AND EXISTS (SELECT 1 FROM auth.identities i WHERE i.user_id = a.id AND i.provider = 'email')
		  AND NOT EXISTS (SELECT 1 FROM auth.identities i WHERE i.user_id = a.id AND i.provider <> 'email')
	`, strings.ToLower(email)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	return id, err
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
	user, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("get user profile: %w", err)
	}
	return user, nil
}

func (r *UserRepository) UpdateProfile(ctx context.Context, id string, update models.ProfileUpdate) (*models.User, error) {
	user, err := scanUser(r.db.QueryRow(ctx, `
		UPDATE users
		SET full_name = CASE WHEN $2::text IS NULL THEN full_name ELSE NULLIF($2, '') END,
		    phone = CASE WHEN $3::text IS NULL THEN phone ELSE NULLIF($3, '') END,
		    delivery_address = CASE WHEN $4::text IS NULL THEN delivery_address ELSE NULLIF($4, '') END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING `+userColumns, id, update.FullName, update.Phone, update.DeliveryAddress))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return user, err
}

func scanUser(row pgx.Row) (*models.User, error) {
	var user models.User
	if err := row.Scan(&user.ID, &user.Email, &user.FullName, &user.Phone, &user.DeliveryAddress, &user.Role, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return nil, err
	}
	return &user, nil
}
