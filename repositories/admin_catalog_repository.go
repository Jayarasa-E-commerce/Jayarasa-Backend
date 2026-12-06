package repositories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"jayarasa-backend/models"
	"jayarasa-backend/productphotos"
)

var (
	ErrCatalogDuplicate = errors.New("a catalog entry with the same unique fields already exists")
	ErrCatalogReference = errors.New("a referenced catalog entry does not exist")
)

// The SQL fragments are fixed for each resource. Only query parameters come from requests.
type CatalogResource[Input, Record any] struct {
	db         *pgxpool.Pool
	table      string
	columns    string
	join       string
	insert     string
	replace    string
	parameters func(Input) []any
	scan       pgx.RowToFunc[Record]
}

func (r CatalogResource[Input, Record]) List(ctx context.Context, limit int32, offset int64) ([]Record, error) {
	rows, err := r.db.Query(ctx, `SELECT `+r.columns+` FROM `+r.table+` entry `+r.join+`
		ORDER BY entry.created_at DESC, entry.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, r.scan)
}

func (r CatalogResource[Input, Record]) Get(ctx context.Context, id string) (Record, error) {
	return r.queryOne(ctx, `SELECT `+r.columns+` FROM `+r.table+` entry `+r.join+` WHERE entry.id = $1`, id)
}

func (r CatalogResource[Input, Record]) Create(ctx context.Context, input Input) (Record, error) {
	return r.write(ctx, r.insert, r.parameters(input))
}

func (r CatalogResource[Input, Record]) Replace(ctx context.Context, id string, input Input) (Record, error) {
	return r.write(ctx, r.replace, append(r.parameters(input), id))
}

func (r CatalogResource[Input, Record]) write(ctx context.Context, statement string, args []any) (Record, error) {
	return r.queryOne(ctx, `WITH saved AS (`+statement+` RETURNING *) SELECT `+r.columns+` FROM saved entry `+r.join, args...)
}

func (r CatalogResource[Input, Record]) queryOne(ctx context.Context, query string, args ...any) (Record, error) {
	var record Record
	rows, err := r.db.Query(ctx, query, args...)
	if err == nil {
		record, err = pgx.CollectExactlyOneRow(rows, r.scan)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return record, ErrNotFound
	}
	var dbError *pgconn.PgError
	if errors.As(err, &dbError) {
		switch dbError.Code {
		case "23505":
			return record, ErrCatalogDuplicate
		case "23503":
			return record, ErrCatalogReference
		}
	}
	return record, err
}

func AdminCategories(db *pgxpool.Pool) CatalogResource[models.CategoryInput, models.Category] {
	return CatalogResource[models.CategoryInput, models.Category]{
		db:      db,
		table:   "categories",
		columns: "id, name, slug, description, is_active, created_at, updated_at",
		insert:  `INSERT INTO categories (name, slug, description, is_active) VALUES ($1, $2, $3, $4)`,
		replace: `UPDATE categories SET name = $1, slug = $2, description = $3, is_active = $4, updated_at = NOW() WHERE id = $5`,
		parameters: func(input models.CategoryInput) []any {
			return []any{input.Name, input.Slug, input.Description, activeByDefault(input.IsActive)}
		},
		scan: pgx.RowToStructByName[models.Category],
	}
}

func AdminPackageSizes(db *pgxpool.Pool) CatalogResource[models.PackageSizeInput, models.PackageSize] {
	return CatalogResource[models.PackageSizeInput, models.PackageSize]{
		db:      db,
		table:   "package_sizes",
		columns: "id, name, weight_grams, is_active, created_at",
		insert:  `INSERT INTO package_sizes (name, weight_grams, is_active) VALUES ($1, $2, $3)`,
		replace: `UPDATE package_sizes SET name = $1, weight_grams = $2, is_active = $3 WHERE id = $4`,
		parameters: func(input models.PackageSizeInput) []any {
			return []any{input.Name, input.WeightGrams, activeByDefault(input.IsActive)}
		},
		scan: pgx.RowToStructByName[models.PackageSize],
	}
}

func AdminProducts(db *pgxpool.Pool) CatalogResource[models.ProductInput, models.Product] {
	return CatalogResource[models.ProductInput, models.Product]{
		db:    db,
		table: "products",
		columns: `id, category_id, name, slug, description, image_url, is_active, created_at, updated_at,
			COALESCE(` + productVariantAggregate + ` FROM product_variants pv
			JOIN package_sizes ps ON ps.id = pv.package_size_id WHERE pv.product_id = entry.id), '[]'::jsonb)`,
		insert: `INSERT INTO products (category_id, name, slug, description, image_url, is_active)
			VALUES ($1, $2, $3, $4, CASE WHEN $7::boolean THEN $5::text END, $6)`,
		replace: `UPDATE products SET category_id = $1, name = $2, slug = $3, description = $4,
			image_url = CASE WHEN $7::boolean THEN $5::text ELSE image_url END, is_active = $6, updated_at = NOW() WHERE id = $8`,
		parameters: func(input models.ProductInput) []any {
			return []any{input.CategoryID, input.Name, input.Slug, input.Description, input.ImageURL.URL, activeByDefault(input.IsActive), input.ImageURL.Present}
		},
		scan: scanAdminProduct,
	}
}

func AdminProductVariants(db *pgxpool.Pool) CatalogResource[models.ProductVariantInput, models.ProductVariant] {
	return CatalogResource[models.ProductVariantInput, models.ProductVariant]{
		db:    db,
		table: "product_variants",
		columns: `entry.id, entry.product_id, entry.package_size_id, ps.name AS package_size_name, entry.price::text AS price,
			entry.stock_quantity, entry.is_active, entry.created_at, entry.updated_at`,
		join: `JOIN package_sizes ps ON ps.id = entry.package_size_id`,
		insert: `INSERT INTO product_variants (product_id, package_size_id, price, is_active)
			VALUES ($1, $2, ($3::text)::numeric, $4)`,
		replace: `UPDATE product_variants SET price = ($3::text)::numeric, is_active = $4, updated_at = NOW()
			WHERE id = $5 AND product_id = $1 AND package_size_id = $2`,
		parameters: func(input models.ProductVariantInput) []any {
			return []any{input.ProductID, input.PackageSizeID, input.Price, activeByDefault(input.IsActive)}
		},
		scan: pgx.RowToStructByName[models.ProductVariant],
	}
}

func AdminSuppliers(db *pgxpool.Pool) CatalogResource[models.SupplierInput, models.Supplier] {
	return CatalogResource[models.SupplierInput, models.Supplier]{
		db:      db,
		table:   "suppliers",
		columns: "id, name, phone, email, materials, is_active, created_at, updated_at",
		insert:  `INSERT INTO suppliers (name, phone, email, materials, is_active) VALUES ($1, $2, $3, $4, $5)`,
		replace: `UPDATE suppliers SET name = $1, phone = $2, email = $3, materials = $4, is_active = $5, updated_at = NOW() WHERE id = $6`,
		parameters: func(input models.SupplierInput) []any {
			return []any{input.Name, input.Phone, input.Email, input.Materials, activeByDefault(input.IsActive)}
		},
		scan: pgx.RowToStructByName[models.Supplier],
	}
}

func scanAdminProduct(row pgx.CollectableRow) (models.Product, error) {
	var product models.Product
	var variants []byte
	err := row.Scan(&product.ID, &product.CategoryID, &product.Name, &product.Slug, &product.Description,
		&product.ImageURL, &product.IsActive, &product.CreatedAt, &product.UpdatedAt, &variants)
	if err != nil {
		return product, err
	}
	product.ImageURL = productphotos.ManagedURL(product.ImageURL)
	product.Variants, err = decodeProductVariants(product.ID, variants)
	return product, err
}

func activeByDefault(active *bool) bool {
	return active == nil || *active
}
