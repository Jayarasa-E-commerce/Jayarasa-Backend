package repositories

import (
	"context"
	"errors"
	"fmt"

	"jayarasa-backend/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PackageSizeRepository struct {
	db *pgxpool.Pool
}

func NewPackageSizeRepository(db *pgxpool.Pool) *PackageSizeRepository {
	return &PackageSizeRepository{
		db: db,
	}
}

func (r *PackageSizeRepository) GetActivePackageSizes(
	ctx context.Context,
) ([]models.PackageSize, error) {
	query := `
		SELECT
			id,
			name,
			weight_grams,
			is_active,
			created_at
		FROM package_sizes
		WHERE is_active = TRUE
		ORDER BY weight_grams ASC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query active package sizes: %w", err)
	}
	defer rows.Close()

	packageSizes := make([]models.PackageSize, 0)

	for rows.Next() {
		var packageSize models.PackageSize

		err := rows.Scan(
			&packageSize.ID,
			&packageSize.Name,
			&packageSize.WeightGrams,
			&packageSize.IsActive,
			&packageSize.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan package size: %w", err)
		}

		packageSizes = append(packageSizes, packageSize)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate package sizes: %w", err)
	}

	return packageSizes, nil
}

func (r *PackageSizeRepository) GetPackageSizeByID(
	ctx context.Context,
	id string,
) (*models.PackageSize, error) {
	query := `
		SELECT
			id,
			name,
			weight_grams,
			is_active,
			created_at
		FROM package_sizes
		WHERE id = $1
	`

	var packageSize models.PackageSize

	err := r.db.QueryRow(ctx, query, id).Scan(
		&packageSize.ID,
		&packageSize.Name,
		&packageSize.WeightGrams,
		&packageSize.IsActive,
		&packageSize.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("query package size by ID: %w", err)
	}

	return &packageSize, nil
}
