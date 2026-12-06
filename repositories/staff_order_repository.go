package repositories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"jayarasa-backend/models"
)

var ErrOrderTransition = errors.New("order cannot move to the requested status")

func (r *OrderRepository) ListForStaff(ctx context.Context, status string, limit int32, offset int64) ([]models.Order, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+orderColumns+` FROM orders
		WHERE (NULLIF($1, '')::order_status IS NULL OR status = NULLIF($1, '')::order_status)
		ORDER BY created_at DESC, id LIMIT $2 OFFSET $3
	`, status, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Order, error) { return scanOrder(row) })
}

func (r *OrderRepository) GetForStaff(ctx context.Context, orderID string) (models.OrderDetail, error) {
	return r.getDetail(ctx, r.db.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1`, orderID))
}

func (r *OrderRepository) AdvanceFulfillment(ctx context.Context, orderID, target string) (models.Order, error) {
	previous := models.FulfillmentPrevious(target)
	if previous == "" {
		return models.Order{}, ErrOrderTransition
	}
	return r.changeStatus(ctx, orderID, target, func(_ pgx.Tx, order models.Order) error {
		if order.Status != previous {
			return ErrOrderTransition
		}
		return nil
	})
}

func (r *OrderRepository) Cancel(ctx context.Context, orderID, adminID string) (models.Order, error) {
	return r.changeStatus(ctx, orderID, models.OrderCancelled, func(tx pgx.Tx, order models.Order) error {
		switch order.Status {
		case models.OrderPending, models.OrderProcessing, models.OrderReadyForDispatch:
			return restoreOrderStock(ctx, tx, order, adminID)
		default:
			return ErrOrderTransition
		}
	})
}

func (r *OrderRepository) changeStatus(ctx context.Context, orderID, target string, beforeUpdate func(pgx.Tx, models.Order) error) (models.Order, error) {
	var order models.Order
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		order, err = scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, orderID))
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case order.Status == target:
			return nil
		}
		if err := beforeUpdate(tx, order); err != nil {
			return err
		}
		order, err = scanOrder(tx.QueryRow(ctx, `
			UPDATE orders SET status = $2, updated_at = NOW() WHERE id = $1 RETURNING `+orderColumns,
			orderID, target))
		return err
	})
	return order, err
}

func restoreOrderStock(ctx context.Context, tx pgx.Tx, order models.Order, adminID string) error {
	// Take variant locks in the same order as checkout. Older order items may lack a variant ID.
	_, err := tx.Exec(ctx, `
		SELECT pv.id FROM product_variants pv
		WHERE pv.id IN (SELECT product_variant_id FROM order_items WHERE order_id = $1)
		ORDER BY pv.id FOR UPDATE
	`, order.ID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		WITH quantities AS (
			SELECT product_variant_id, SUM(quantity) AS quantity
			FROM order_items WHERE order_id = $1 AND product_variant_id IS NOT NULL GROUP BY product_variant_id
		), restored AS (
			UPDATE product_variants pv SET stock_quantity = pv.stock_quantity + quantities.quantity, updated_at = NOW()
			FROM quantities WHERE pv.id = quantities.product_variant_id RETURNING pv.id, quantities.quantity
		)
		INSERT INTO inventory_adjustments (product_variant_id, quantity, adjustment_type, reason, created_by)
		SELECT id, quantity, 'ADJUSTMENT', $2, $3 FROM restored
	`, order.ID, "Order cancelled: "+order.OrderNumber, adminID)
	var dbError *pgconn.PgError
	if errors.As(err, &dbError) && dbError.Code == "22003" {
		return ErrStockRange
	}
	return err
}
