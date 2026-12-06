package models

import "encoding/json"

// Prices are decimal strings to match the public catalog and preserve exact amounts.
type CategoryInput struct {
	Name        string  `json:"name" binding:"required,max=100"`
	Slug        string  `json:"slug" binding:"required,max=120"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"is_active"`
}

type PackageSizeInput struct {
	Name        string `json:"name" binding:"required,max=50"`
	WeightGrams int32  `json:"weight_grams" binding:"min=1"`
	IsActive    *bool  `json:"is_active"`
}

type ProductInput struct {
	CategoryID  string          `json:"category_id" binding:"required,uuid"`
	Name        string          `json:"name" binding:"required,max=200"`
	Slug        string          `json:"slug" binding:"required,max=220"`
	Description *string         `json:"description"`
	ImageURL    ProductImageURL `json:"image_url"`
	IsActive    *bool           `json:"is_active"`
}

// A missing field preserves the current photo; an explicit null removes it.
type ProductImageURL struct {
	URL     *string
	Present bool
}

func (p *ProductImageURL) UnmarshalJSON(data []byte) error {
	p.Present = true
	return json.Unmarshal(data, &p.URL)
}

type ProductVariantInput struct {
	ProductID     string `json:"product_id" binding:"required,uuid"`
	PackageSizeID string `json:"package_size_id" binding:"required,uuid"`
	Price         string `json:"price" binding:"required"`
	IsActive      *bool  `json:"is_active"`
}

type SupplierInput struct {
	Name      string  `json:"name" binding:"required,max=150"`
	Phone     *string `json:"phone" binding:"omitempty,max=30"`
	Email     *string `json:"email" binding:"omitempty,email,max=255"`
	Materials *string `json:"materials"`
	IsActive  *bool   `json:"is_active"`
}
