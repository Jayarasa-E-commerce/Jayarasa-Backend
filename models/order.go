
package models

import "time"

type Order struct {
    ID              string    `json:"id" db:"id"`
    OrderNumber     string    `json:"order_number" db:"order_number"`
    CustomerID      string    `json:"customer_id" db:"customer_id"`
    Status          string    `json:"status" db:"status"`
    CustomerName    string    `json:"customer_name" db:"customer_name"`
    CustomerPhone   string    `json:"customer_phone" db:"phone"`
    DeliveryAddress string    `json:"delivery_address" db:"delivery_address"`
    Subtotal        string    `json:"subtotal" db:"subtotal"`
    DeliveryFee     string    `json:"delivery_fee" db:"delivery_fee"`
    Total           string    `json:"total" db:"total"`
    CreatedAt       time.Time `json:"created_at" db:"created_at"`
    UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}
