
package routes

import (
	"github.com/gin-gonic/gin"
	"jayarasa-backend/handlers"
)

func RegisterCategoryRoutes(
	api *gin.RouterGroup,
	categoryHandler *handlers.CategoryHandler,
) {
	api.GET("/categories", categoryHandler.GetActiveCategories)
}
