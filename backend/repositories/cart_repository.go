package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"jayarasa-backend/models"
)

var (
	ErrNotFound           = errors.New("record not found")
	ErrVariantUnavailable = errors.New("the selected size is unavailable or has insufficient stock")
)

const catalogVariantJoins = `
	JOIN products p ON p.id = pv.product_id
	JOIN categories c ON c.id = p.category_id
	JOIN package_sizes ps ON ps.id = pv.package_size_id
`

const catalogVariantVisible = `(pv.is_active AND p.is_active AND c.is_active AND ps.is_active)`

type CartRepository struct {
	db *pgxpool.Pool
}

func NewCartRepository(db *pgxpool.Pool) *CartRepository {
	return &CartRepository{db: db}
}

func (r *CartRepository) Get(ctx context.Context, customerID string) (models.CartView, error) {
	cart := models.CartView{Items: []models.CartLine{}, Subtotal: "0.00"}
	rows, err := r.db.Query(ctx, `
		SELECT ci.id, ci.product_variant_id, ci.quantity, p.name, ps.name, pv.price::text,
			(pv.price * ci.quantity)::text, pv.stock_quantity,
			`+catalogVariantVisible+` AND pv.stock_quantity >= ci.quantity,
			(SUM(pv.price * ci.quantity) OVER ())::text
		FROM cart_items ci
		JOIN carts cart ON cart.id = ci.cart_id
		JOIN product_variants pv ON pv.id = ci.product_variant_id
		`+catalogVariantJoins+`
		WHERE cart.user_id = $1
		ORDER BY ci.created_at, ci.id
	`, customerID)
	if err != nil {
		return cart, err
	}
	defer rows.Close()
	for rows.Next() {
		var item models.CartLine
		err = rows.Scan(&item.ID, &item.ProductVariantID, &item.Quantity, &item.ProductName, &item.PackageSizeName,
			&item.UnitPrice, &item.Subtotal, &item.StockQuantity, &item.Available, &cart.Subtotal)
		if err != nil {
			return cart, err
		}
		cart.Items = append(cart.Items, item)
	}
	return cart, rows.Err()
}

func (r *CartRepository) Add(ctx context.Context, customerID, variantID string, quantity int32) (models.CartItem, error) {
	var item models.CartItem
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO carts (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, customerID)
		if err != nil {
			return err
		}
		cartID, err := lockCart(ctx, tx, customerID)
		if err != nil {
			return err
		}
		var currentQuantity int32
		err = tx.QueryRow(ctx, `SELECT quantity FROM cart_items WHERE cart_id = $1 AND product_variant_id = $2`, cartID, variantID).Scan(&currentQuantity)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		total := int64(currentQuantity) + int64(quantity)
		if err := checkVariantStock(ctx, tx, variantID, total); err != nil {
			return err
		}
		item, err = scanCartItem(tx.QueryRow(ctx, `
			INSERT INTO cart_items (cart_id, product_variant_id, quantity) VALUES ($1, $2, $3)
			ON CONFLICT (cart_id, product_variant_id) DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = NOW()
			RETURNING id, cart_id, product_variant_id, quantity, created_at, updated_at
		`, cartID, variantID, int32(total)))
		return err
	})
	return item, err
}

func (r *CartRepository) SetQuantity(ctx context.Context, customerID, itemID string, quantity int32) (models.CartItem, error) {
	var item models.CartItem
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cartID, err := lockCart(ctx, tx, customerID)
		if err != nil {
			return err
		}
		var variantID string
		err = tx.QueryRow(ctx, `SELECT product_variant_id FROM cart_items WHERE id = $1 AND cart_id = $2`, itemID, cartID).Scan(&variantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := checkVariantStock(ctx, tx, variantID, int64(quantity)); err != nil {
			return err
		}
		item, err = scanCartItem(tx.QueryRow(ctx, `
			UPDATE cart_items SET quantity = $3, updated_at = NOW() WHERE id = $1 AND cart_id = $2
			RETURNING id, cart_id, product_variant_id, quantity, created_at, updated_at
		`, itemID, cartID, quantity))
		return err
	})
	return item, err
}

func (r *CartRepository) Remove(ctx context.Context, customerID, itemID string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cartID, err := lockCart(ctx, tx, customerID)
		if err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE id = $1 AND cart_id = $2`, itemID, cartID)
		if err == nil && result.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// Every cart mutation and checkout takes this lock before reading or changing cart items.
func lockCart(ctx context.Context, tx pgx.Tx, customerID string) (string, error) {
	var cartID string
	err := tx.QueryRow(ctx, `SELECT id FROM carts WHERE user_id = $1 FOR UPDATE`, customerID).Scan(&cartID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return cartID, err
}

func checkVariantStock(ctx context.Context, tx pgx.Tx, variantID string, quantity int64) error {
	var available bool
	err := tx.QueryRow(ctx, `
		SELECT `+catalogVariantVisible+` AND pv.stock_quantity >= $2::bigint
		FROM product_variants pv `+catalogVariantJoins+` WHERE pv.id = $1
	`, variantID, quantity).Scan(&available)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !available) {
		return ErrVariantUnavailable
	}
	return err
}

func scanCartItem(row pgx.Row) (models.CartItem, error) {
	var item models.CartItem
	err := row.Scan(&item.ID, &item.CartID, &item.ProductVariantID, &item.Quantity, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return item, fmt.Errorf("save cart item: %w", err)
	}
	return item, nil
}
