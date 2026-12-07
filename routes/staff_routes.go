package routes

import (
	"github.com/gin-gonic/gin"
	"jayarasa-backend/handlers"
	"jayarasa-backend/middleware"
)

func RegisterWorkerRoutes(api *gin.RouterGroup, orders *handlers.OrderHandler) {
	worker := api.Group("/worker", middleware.RequireRole("WORKER"))
	worker.GET("/orders", orders.ListForStaff)
	worker.GET("/orders/:id", orders.GetForStaff)
	worker.PATCH("/orders/:id/status", orders.AdvanceFulfillment)
}

func RegisterAdminRoutes(api *gin.RouterGroup, orders *handlers.OrderHandler, inventory *handlers.InventoryHandler) *gin.RouterGroup {
	admin := api.Group("/admin", middleware.RequireRole("ADMIN"))
	admin.GET("/orders", orders.ListForStaff)
	admin.GET("/orders/:id", orders.GetForStaff)
	admin.POST("/orders/:id/cancel", orders.Cancel)
	admin.GET("/inventory-adjustments", inventory.List)
	admin.POST("/inventory-adjustments", inventory.Adjust)
	return admin
}

func RegisterAdminCatalog[Input, Record any](admin *gin.RouterGroup, path string, catalog *handlers.CatalogHandler[Input, Record]) {
	resource := admin.Group(path)
	resource.GET("", catalog.List)
	resource.POST("", catalog.Create)
	resource.GET("/:id", catalog.Get)
	resource.PUT("/:id", catalog.Replace)
}
