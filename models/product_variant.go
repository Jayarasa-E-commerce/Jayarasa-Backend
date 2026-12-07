package models

import "time"

type ProductVariant struct {
	ID              string    `json:"id" db:"id"`
	ProductID       string    `json:"product_id" db:"product_id"`
	PackageSizeID   string    `json:"package_size_id" db:"package_size_id"`
	PackageSizeName string    `json:"package_size_name" db:"package_size_name"`
	Price           string    `json:"price" db:"price"`
	StockQuantity   int       `json:"stock_quantity" db:"stock_quantity"`
	IsActive        bool      `json:"is_active" db:"is_active"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}
