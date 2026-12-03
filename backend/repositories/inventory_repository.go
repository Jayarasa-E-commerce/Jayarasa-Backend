package repositories

import (
	"context"
	"errors"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jayarasa-backend/models"
)

var (
	ErrStockRange        = errors.New("resulting stock quantity is outside the supported range")
	ErrInventoryKeyReuse = errors.New("inventory key was already used with a different adjustment")
)

const adjustmentColumns = `id, product_variant_id, quantity, adjustment_type, reason, created_by, created_at`

type InventoryRepository struct {
	db *pgxpool.Pool
}

func NewInventoryRepository(db *pgxpool.Pool) *InventoryRepository {
	return &InventoryRepository{db: db}
}

func (r *InventoryRepository) List(ctx context.Context, variantID string, limit int32, offset int64) ([]models.InventoryAdjustment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+adjustmentColumns+` FROM inventory_adjustments
		WHERE (NULLIF($1, '')::uuid IS NULL OR product_variant_id = NULLIF($1, '')::uuid)
		ORDER BY created_at DESC, id LIMIT $2 OFFSET $3
	`, variantID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[models.InventoryAdjustment])
}

func (r *InventoryRepository) Adjust(ctx context.Context, adminID, key, variantID string, quantity int32, kind, reason string) (models.InventoryAdjustment, bool, error) {
	var adjustment models.InventoryAdjustment
	var created bool
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var stock int32
		err := tx.QueryRow(ctx, `SELECT stock_quantity FROM product_variants WHERE id = $1 FOR NO KEY UPDATE`, variantID).Scan(&stock)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		args := []any{adminID, key, variantID, quantity, kind, reason}
		rows, err := tx.Query(ctx, `
			INSERT INTO inventory_adjustments (created_by, request_key, product_variant_id, quantity, adjustment_type, reason)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
			ON CONFLICT (created_by, request_key) DO NOTHING RETURNING `+adjustmentColumns, args...)
		if err != nil {
			return err
		}
		adjustment, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[models.InventoryAdjustment])
		if errors.Is(err, pgx.ErrNoRows) {
			adjustment, err = replayAdjustment(ctx, tx, args)
			return err
		}
		if err != nil {
			return err
		}

		nextStock := int64(stock) + int64(quantity)
		if nextStock < 0 || nextStock > math.MaxInt32 {
			return ErrStockRange
		}
		_, err = tx.Exec(ctx, `UPDATE product_variants SET stock_quantity = $2, updated_at = NOW() WHERE id = $1`, variantID, int32(nextStock))
		if err != nil {
			return err
		}
		created = true
		return nil
	})
	return adjustment, created, err
}

func replayAdjustment(ctx context.Context, tx pgx.Tx, args []any) (models.InventoryAdjustment, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+adjustmentColumns+` FROM inventory_adjustments WHERE created_by = $1 AND request_key = $2
			AND product_variant_id = $3 AND quantity = $4 AND adjustment_type = $5
			AND reason IS NOT DISTINCT FROM NULLIF($6, '')
	`, args...)
	if err != nil {
		return models.InventoryAdjustment{}, err
	}
	adjustment, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[models.InventoryAdjustment])
	if errors.Is(err, pgx.ErrNoRows) {
		return models.InventoryAdjustment{}, ErrInventoryKeyReuse
	}
	return adjustment, err
}
