package routes

import (
	"github.com/gin-gonic/gin"
	"jayarasa-backend/handlers"
	"jayarasa-backend/middleware"
)

func RegisterCustomerRoutes(api *gin.RouterGroup, cart *handlers.CartHandler, orders *handlers.OrderHandler) {
	customer := api.Group("", middleware.RequireRole("CUSTOMER"))
	customer.GET("/cart", cart.Get)
	customer.POST("/cart/items", cart.Add)
	customer.PATCH("/cart/items/:id", cart.SetQuantity)
	customer.DELETE("/cart/items/:id", cart.Remove)
	customer.POST("/orders", orders.Checkout)
	customer.GET("/orders", orders.List)
	customer.GET("/orders/track", orders.Track)
	customer.GET("/orders/:id", orders.Get)
}
