package models

type OrderDetail struct {
	Order
	Items []OrderItem `json:"items"`
}

type CheckoutDetails struct {
	CustomerName    string
	Phone           string
	DeliveryAddress string
}
