
package models

import "time"

type OrderItem struct {
    ID               string    `json:"id" db:"id"`
    OrderID          string    `json:"order_id" db:"order_id"`
    ProductVariantID *string   `json:"product_variant_id" db:"product_variant_id"`
    ProductName      string    `json:"product_name" db:"product_name"`
    PackageSizeName  string    `json:"package_size_name" db:"package_size_name"`
    UnitPrice        string    `json:"unit_price" db:"unit_price"`
    Quantity         int       `json:"quantity" db:"quantity"`
    Subtotal         string    `json:"subtotal" db:"subtotal"`
    CreatedAt        time.Time `json:"created_at" db:"created_at"`
}
