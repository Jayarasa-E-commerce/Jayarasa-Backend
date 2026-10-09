
package models

import "time"

type CartItem struct {
    ID               string    `json:"id" db:"id"`
    CartID           string    `json:"cart_id" db:"cart_id"`
    ProductVariantID string    `json:"product_variant_id" db:"product_variant_id"`
    Quantity         int       `json:"quantity" db:"quantity"`
    CreatedAt        time.Time `json:"created_at" db:"created_at"`
    UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}
