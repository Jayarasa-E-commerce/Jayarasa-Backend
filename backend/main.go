package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"jayarasa-backend/config"
	"jayarasa-backend/database"
	"jayarasa-backend/handlers"
	"jayarasa-backend/middleware"
	"jayarasa-backend/repositories"
	"jayarasa-backend/routes"
	"jayarasa-backend/services"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	router := newRouter(db, cfg.SupabaseURL, cfg.SupabasePublishableKey)
	log.Printf("Server running on :%s", cfg.AppPort)
	if err := router.Run(":" + cfg.AppPort); err != nil {
		log.Fatal(err)
	}
}

func newRouter(db *pgxpool.Pool, supabaseURL, supabaseKey string) *gin.Engine {
	router := gin.Default()

	// Product API
	productRepo := repositories.NewProductRepository(db)
	productService := services.NewProductService(productRepo)
	productHandler := handlers.NewProductHandler(productService)

	// Category API
	categoryRepo := repositories.NewCategoryRepository(db)
	categoryService := services.NewCategoryService(categoryRepo)
	categoryHandler := handlers.NewCategoryHandler(categoryService)

	// API routes
	api := router.Group("/api")
	routes.RegisterProductRoutes(api, productHandler)
	routes.RegisterCategoryRoutes(api, categoryHandler)
	packageSizes := handlers.NewPackageSizeHandler(services.NewPackageSizeService(repositories.NewPackageSizeRepository(db)))
	api.GET("/package-sizes", packageSizes.GetActivePackageSizes)
	api.GET("/package-sizes/:id", packageSizes.GetPackageSizeByID)
	auth := services.NewAuthService(repositories.NewUserRepository(db), supabaseURL, supabaseKey)
	protected := api.Group("", middleware.RequireUser(auth))
	protected.GET("/me", func(c *gin.Context) {
		c.JSON(200, gin.H{"data": middleware.CurrentUser(c)})
	})
	orders := handlers.NewOrderHandler(repositories.NewOrderRepository(db))
	routes.RegisterCustomerRoutes(protected, handlers.NewCartHandler(repositories.NewCartRepository(db)), orders)
	routes.RegisterWorkerRoutes(protected, orders)
	admin := routes.RegisterAdminRoutes(protected, orders, handlers.NewInventoryHandler(repositories.NewInventoryRepository(db)))
	routes.RegisterAdminCatalog(admin, "/categories", handlers.NewAdminCategoryHandler(repositories.AdminCategories(db)))
	routes.RegisterAdminCatalog(admin, "/package-sizes", handlers.NewAdminPackageSizeHandler(repositories.AdminPackageSizes(db)))
	routes.RegisterAdminCatalog(admin, "/products", handlers.NewAdminProductHandler(repositories.AdminProducts(db)))
	routes.RegisterAdminCatalog(admin, "/product-variants", handlers.NewAdminProductVariantHandler(repositories.AdminProductVariants(db)))
	routes.RegisterAdminCatalog(admin, "/suppliers", handlers.NewAdminSupplierHandler(repositories.AdminSuppliers(db)))

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status": "ok",
		})
	})

	// Database health check
	router.GET("/health/db", func(c *gin.Context) {
		if err := db.Ping(c.Request.Context()); err != nil {
			c.JSON(503, gin.H{
				"status":   "error",
				"database": "unavailable",
			})
			return
		}

		c.JSON(200, gin.H{
			"status":   "ok",
			"database": "connected",
		})
	})

	return router
}
