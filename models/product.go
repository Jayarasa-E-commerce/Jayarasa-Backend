
package models

import "time"

type Product struct {
	ID          string           `json:"id" db:"id"`
	CategoryID  string           `json:"category_id" db:"category_id"`
	Name        string           `json:"name" db:"name"`
	Slug        string           `json:"slug" db:"slug"`
	Description *string          `json:"description" db:"description"`
	ImageURL    *string          `json:"image_url" db:"image_url"`
	IsActive    bool             `json:"is_active" db:"is_active"`
	Variants    []ProductVariant `json:"variants"`
	CreatedAt   time.Time        `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at" db:"updated_at"`
}
