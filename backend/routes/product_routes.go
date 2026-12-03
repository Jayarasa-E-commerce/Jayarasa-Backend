
package routes

import (
	"github.com/gin-gonic/gin"
	"jayarasa-backend/handlers"
)

func RegisterProductRoutes(
	api *gin.RouterGroup,
	productHandler *handlers.ProductHandler,
) {
	api.GET("/products", productHandler.GetActiveProducts)
	api.GET("/products/:id", productHandler.GetProductByID)
}
