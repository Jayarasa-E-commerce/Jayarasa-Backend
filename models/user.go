package models

import "time"

type User struct {
	ID              string    `json:"id" db:"id"`
	Email           string    `json:"email" db:"email"`
	FullName        *string   `json:"full_name" db:"full_name"`
	Phone           *string   `json:"phone" db:"phone"`
	DeliveryAddress *string   `json:"delivery_address" db:"delivery_address"`
	Role            string    `json:"role" db:"role"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}

type ProfileUpdate struct {
	FullName        *string `json:"full_name"`
	Phone           *string `json:"phone"`
	DeliveryAddress *string `json:"delivery_address"`
}
