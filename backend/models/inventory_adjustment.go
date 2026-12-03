
package models

import "time"

type InventoryAdjustment struct {
    ID               string    `json:"id" db:"id"`
    ProductVariantID string    `json:"product_variant_id" db:"product_variant_id"`
    Quantity         int       `json:"quantity" db:"quantity"`
    Type             string    `json:"adjustment_type" db:"adjustment_type"`
    Reason           *string   `json:"reason" db:"reason"`
    CreatedBy        *string   `json:"created_by" db:"created_by"`
    CreatedAt        time.Time `json:"created_at" db:"created_at"`
}
