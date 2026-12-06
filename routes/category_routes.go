package routes

import (
	"jayarasa-backend/handlers"

	"github.com/gin-gonic/gin"
)

func RegisterCategoryRoutes(
	api *gin.RouterGroup,
	categoryHandler *handlers.CategoryHandler,
) {
	api.GET("/categories", categoryHandler.GetActiveCategories)
	api.GET("/categories/:id", categoryHandler.GetCategoryByID)
}
