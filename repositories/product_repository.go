package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"jayarasa-backend/models"

	"errors"
	"github.com/jackc/pgx/v5"
)

type ProductRepository struct {
	db *pgxpool.Pool
}

func NewProductRepository(db *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{db: db}
}

type productVariantRow struct {
	ID              string    `json:"id"`
	PackageSizeID   string    `json:"package_size_id"`
	PackageSizeName string    `json:"package_size_name"`
	Price           string    `json:"price"`
	StockQuantity   int       `json:"stock_quantity"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (r *ProductRepository) GetActiveProducts(
	ctx context.Context,
	search string,
	categorySlug string,
	page int,
	limit int,
) ([]models.Product, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	offset := (page - 1) * limit

	query := `
		SELECT
			p.id,
			p.category_id,
			p.name,
			p.slug,
			p.description,
			p.image_url,
			p.is_active,
			p.created_at,
			p.updated_at,
			COUNT(*) OVER() AS total_count,
			COALESCE(
				(
					SELECT jsonb_agg(
						jsonb_build_object(
							'id', pv.id,
							'package_size_id', ps.id,
							'package_size_name', ps.name,
							'price', pv.price::text,
							'stock_quantity', pv.stock_quantity,
							'is_active', pv.is_active,
							'created_at', pv.created_at,
							'updated_at', pv.updated_at
						)
						ORDER BY ps.weight_grams
					)
					FROM product_variants pv
					JOIN package_sizes ps ON ps.id = pv.package_size_id
					WHERE pv.product_id = p.id
						AND pv.is_active = TRUE
				),
				'[]'::jsonb
			) AS variants
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.is_active = TRUE
			AND ($1 = '' OR p.name ILIKE '%' || $1 || '%')
			AND ($2 = '' OR c.slug = $2)
		ORDER BY p.created_at DESC
		LIMIT $3 OFFSET $4
	`

	rows, err := r.db.Query(ctx, query, search, categorySlug, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query active products: %w", err)
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	total := 0
	fmt.Printf("DEBUG: page=%d limit=%d offset=%d\n", page, limit, offset)
	fmt.Printf("DEBUG: SQL query uses LIMIT $3 OFFSET $4\n")
	for rows.Next() {
		var product models.Product
		var variantsJSON []byte

		err := rows.Scan(
			&product.ID,
			&product.CategoryID,
			&product.Name,
			&product.Slug,
			&product.Description,
			&product.ImageURL,
			&product.IsActive,
			&product.CreatedAt,
			&product.UpdatedAt,
			&total,
			&variantsJSON,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}

		var variantRows []productVariantRow
		if err := json.Unmarshal(variantsJSON, &variantRows); err != nil {
			return nil, 0, fmt.Errorf("decode product variants: %w", err)
		}

		product.Variants = make([]models.ProductVariant, 0, len(variantRows))

		for _, variant := range variantRows {
			product.Variants = append(product.Variants, models.ProductVariant{
				ID:              variant.ID,
				ProductID:       product.ID,
				PackageSizeID:   variant.PackageSizeID,
				PackageSizeName: variant.PackageSizeName,
				Price:           variant.Price,
				StockQuantity:   variant.StockQuantity,
				IsActive:        variant.IsActive,
				CreatedAt:       variant.CreatedAt,
				UpdatedAt:       variant.UpdatedAt,
			})
		}

		products = append(products, product)
	}

	fmt.Printf("DEBUG: products returned=%d, total=%d\n", len(products), total)

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate products: %w", err)
	}

	return products, total, nil
}

func (r *ProductRepository) GetProductByID(
	ctx context.Context,
	id string,
) (*models.Product, error) {
	query := `
		SELECT
			p.id,
			p.category_id,
			p.name,
			p.slug,
			p.description,
			p.image_url,
			p.is_active,
			p.created_at,
			p.updated_at,
			COALESCE(
				jsonb_agg(
					jsonb_build_object(
						'id', pv.id,
						'package_size_id', ps.id,
						'package_size_name', ps.name,
						'price', pv.price::text,
						'stock_quantity', pv.stock_quantity,
						'is_active', pv.is_active,
						'created_at', pv.created_at,
						'updated_at', pv.updated_at
					)
					ORDER BY ps.weight_grams
				) FILTER (WHERE pv.id IS NOT NULL),
				'[]'::jsonb
			) AS variants
		FROM products p
		LEFT JOIN product_variants pv
			ON pv.product_id = p.id
			AND pv.is_active = TRUE
		LEFT JOIN package_sizes ps
			ON ps.id = pv.package_size_id
		WHERE p.id = $1
			AND p.is_active = TRUE
		GROUP BY p.id
	`

	var product models.Product
	var variantsJSON []byte

	err := r.db.QueryRow(ctx, query, id).Scan(
		&product.ID,
		&product.CategoryID,
		&product.Name,
		&product.Slug,
		&product.Description,
		&product.ImageURL,
		&product.IsActive,
		&product.CreatedAt,
		&product.UpdatedAt,
		&variantsJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query product by ID: %w", err)
	}

	var variantRows []productVariantRow
	if err := json.Unmarshal(variantsJSON, &variantRows); err != nil {
		return nil, fmt.Errorf("decode product variants: %w", err)
	}

	product.Variants = make([]models.ProductVariant, 0, len(variantRows))

	for _, variant := range variantRows {
		product.Variants = append(product.Variants, models.ProductVariant{
			ID:              variant.ID,
			ProductID:       product.ID,
			PackageSizeID:   variant.PackageSizeID,
			PackageSizeName: variant.PackageSizeName,
			Price:           variant.Price,
			StockQuantity:   variant.StockQuantity,
			IsActive:        variant.IsActive,
			CreatedAt:       variant.CreatedAt,
			UpdatedAt:       variant.UpdatedAt,
		})
	}

	return &product, nil
}
