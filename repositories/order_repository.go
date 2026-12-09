package repositories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"jayarasa-backend/models"
)

var (
	ErrEmptyCart        = errors.New("cart is empty")
	ErrCheckoutKeyReuse = errors.New("checkout key was already used with different delivery details")
	ErrOrderTotalLimit  = errors.New("order total exceeds the allowed amount")
)

const orderColumns = `id, order_number, customer_id, status, customer_name, phone, delivery_address,
	subtotal::text, delivery_fee::text, total::text, created_at, updated_at`

type OrderRepository struct {
	db *pgxpool.Pool
}

func NewOrderRepository(db *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Checkout(ctx context.Context, customerID, key string, details models.CheckoutDetails) (models.OrderDetail, bool, error) {
	var order models.OrderDetail
	created := false
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cartID, err := lockCart(ctx, tx, customerID)
		if errors.Is(err, ErrNotFound) {
			return ErrEmptyCart
		}
		if err != nil {
			return err
		}

		order.Order, err = scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE customer_id = $1 AND checkout_key = $2`, customerID, key))
		if err == nil {
			if order.CustomerName != details.CustomerName || order.CustomerPhone != details.Phone || order.DeliveryAddress != details.DeliveryAddress {
				return ErrCheckoutKeyReuse
			}
			order.Items, err = loadOrderItems(ctx, tx, order.ID)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if err := lockCheckoutVariants(ctx, tx, cartID); err != nil {
			return err
		}
		order.Order, err = scanOrder(tx.QueryRow(ctx, `
			INSERT INTO orders (order_number, customer_id, customer_name, phone, delivery_address, subtotal, total, checkout_key)
			SELECT 'JR-' || upper(left(replace(gen_random_uuid()::text, '-', ''), 26)), $1, $2, $3, $4, amount, amount, $5
			FROM (
				SELECT SUM(pv.price * ci.quantity) AS amount
				FROM cart_items ci JOIN product_variants pv ON pv.id = ci.product_variant_id
				WHERE ci.cart_id = $6
			) totals
			RETURNING `+orderColumns, customerID, details.CustomerName, details.Phone, details.DeliveryAddress, key, cartID))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, product_variant_id, product_name, package_size_name, unit_price, quantity, subtotal)
			SELECT $1, pv.id, p.name, ps.name, pv.price, ci.quantity, pv.price * ci.quantity
			FROM cart_items ci
			JOIN product_variants pv ON pv.id = ci.product_variant_id
			`+catalogVariantJoins+`
			WHERE ci.cart_id = $2
		`, order.ID, cartID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE product_variants pv SET stock_quantity = pv.stock_quantity - ci.quantity, updated_at = NOW()
			FROM cart_items ci WHERE ci.cart_id = $1 AND ci.product_variant_id = pv.id
		`, cartID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE cart_id = $1`, cartID); err != nil {
			return err
		}
		order.Items, err = loadOrderItems(ctx, tx, order.ID)
		created = true
		return err
	})
	var dbError *pgconn.PgError
	if errors.As(err, &dbError) && dbError.Code == "22003" {
		return models.OrderDetail{}, false, ErrOrderTotalLimit
	}
	return order, created, err
}

// Lock shared stock in variant ID order across checkouts. Parent rows are share-locked
// so availability and snapshot labels cannot change before this order commits.
func lockCheckoutVariants(ctx context.Context, tx pgx.Tx, cartID string) error {
	rows, err := tx.Query(ctx, `
		SELECT `+catalogVariantVisible+` AND pv.stock_quantity >= ci.quantity
		FROM cart_items ci
		JOIN product_variants pv ON pv.id = ci.product_variant_id
		`+catalogVariantJoins+`
		WHERE ci.cart_id = $1
		ORDER BY pv.id
		FOR UPDATE OF pv FOR SHARE OF p, c, ps
	`, cartID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var found bool
	for rows.Next() {
		found = true
		var available bool
		if err := rows.Scan(&available); err != nil {
			return err
		}
		if !available {
			return ErrVariantUnavailable
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return ErrEmptyCart
	}
	return nil
}

func (r *OrderRepository) List(ctx context.Context, customerID string) ([]models.Order, error) {
	rows, err := r.db.Query(ctx, `SELECT `+orderColumns+` FROM orders WHERE customer_id = $1 ORDER BY created_at DESC, id`, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Order, error) {
		return scanOrder(row)
	})
}

func (r *OrderRepository) Get(ctx context.Context, customerID, orderID string) (models.OrderDetail, error) {
	return r.getDetail(ctx, r.db.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE customer_id = $1 AND id = $2`, customerID, orderID))
}

func (r *OrderRepository) GetByNumber(ctx context.Context, customerID, orderNumber string) (models.OrderDetail, error) {
	return r.getDetail(ctx, r.db.QueryRow(ctx, `
		SELECT `+orderColumns+` FROM orders
		WHERE customer_id = $1 AND lower(order_number) = lower($2)
		ORDER BY (order_number = $2) DESC, created_at DESC, id LIMIT 1
	`, customerID, orderNumber))
}

func (r *OrderRepository) getDetail(ctx context.Context, row pgx.Row) (models.OrderDetail, error) {
	order, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.OrderDetail{}, ErrNotFound
	}
	if err != nil {
		return models.OrderDetail{}, err
	}
	items, err := loadOrderItems(ctx, r.db, order.ID)
	return models.OrderDetail{Order: order, Items: items}, err
}

func scanOrder(row pgx.Row) (models.Order, error) {
	var o models.Order
	err := row.Scan(&o.ID, &o.OrderNumber, &o.CustomerID, &o.Status, &o.CustomerName, &o.CustomerPhone, &o.DeliveryAddress,
		&o.Subtotal, &o.DeliveryFee, &o.Total, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

type orderItemQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadOrderItems(ctx context.Context, db orderItemQuerier, orderID string) ([]models.OrderItem, error) {
	rows, err := db.Query(ctx, `
		SELECT id, order_id, product_variant_id, product_name, package_size_name, unit_price::text, quantity, subtotal::text, created_at
		FROM order_items WHERE order_id = $1 ORDER BY product_name, package_size_name, id
	`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.OrderItem, error) {
		var item models.OrderItem
		err := row.Scan(&item.ID, &item.OrderID, &item.ProductVariantID, &item.ProductName, &item.PackageSizeName,
			&item.UnitPrice, &item.Quantity, &item.Subtotal, &item.CreatedAt)
		return item, err
	})
}
