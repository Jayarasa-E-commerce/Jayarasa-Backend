package models

type CartView struct {
	Items    []CartLine `json:"items"`
	Subtotal string     `json:"subtotal"`
}

type CartLine struct {
	ID               string `json:"id"`
	ProductVariantID string `json:"product_variant_id"`
	Quantity         int    `json:"quantity"`
	ProductName      string `json:"product_name"`
	PackageSizeName  string `json:"package_size_name"`
	UnitPrice        string `json:"unit_price"`
	Subtotal         string `json:"subtotal"`
	StockQuantity    int    `json:"stock_quantity"`
	Available        bool   `json:"available"`
}
