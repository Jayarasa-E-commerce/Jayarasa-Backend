package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"jayarasa-backend/config"
	"jayarasa-backend/database"
	"jayarasa-backend/handlers"
	"jayarasa-backend/middleware"
	"jayarasa-backend/productphotos"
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

	router, err := newRouter(db, cfg)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Server running on :%s", cfg.AppPort)
	if err := router.Run(":" + cfg.AppPort); err != nil {
		log.Fatal(err)
	}
}

func newRouter(db *pgxpool.Pool, cfg *config.Config) (*gin.Engine, error) {
	var sessions *repositories.SessionRepository
	if len(cfg.SessionEncryptionKey) != 0 {
		var err error
		sessions, err = repositories.NewSessionRepository(db, cfg.SessionEncryptionKey)
		if err != nil {
			return nil, err
		}
	}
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
	photos := productphotos.NewStore(cfg.ProductPhotoDir)
	photoHandler := handlers.NewProductPhotoHandler(photos)
	api.GET(productphotos.ResourcePath+":name", photoHandler.Get)
	api.HEAD(productphotos.ResourcePath+":name", photoHandler.Get)
	routes.RegisterProductRoutes(api, productHandler)
	routes.RegisterCategoryRoutes(api, categoryHandler)
	packageSizes := handlers.NewPackageSizeHandler(services.NewPackageSizeService(repositories.NewPackageSizeRepository(db)))
	api.GET("/package-sizes", packageSizes.GetActivePackageSizes)
	api.GET("/package-sizes/:id", packageSizes.GetPackageSizeByID)
	auth := services.NewAuthService(repositories.NewUserRepository(db), sessions, cfg.SupabaseURL, cfg.SupabasePublishableKey, cfg.SupabaseSecretKey)
	account := handlers.NewAuthHandler(auth, cfg.AppOrigin)
	authRoutes := api.Group("/auth", middleware.RequireOrigin(cfg.AppOrigin))
	authRoutes.POST("/signup", account.SignUp)
	authRoutes.POST("/confirm", account.ConfirmEmail)
	authRoutes.POST("/signin", account.SignIn)
	authRoutes.POST("/signout", account.SignOut)
	registerProtectedRoutes(api, middleware.RequireUser(auth, cfg.AppOrigin), db, photos)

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

	return router, nil
}

func registerProtectedRoutes(api *gin.RouterGroup, requireUser gin.HandlerFunc, db *pgxpool.Pool, photos *productphotos.Store) {
	protected := api.Group("", requireUser)
	profile := handlers.NewProfileHandler(repositories.NewUserRepository(db))
	protected.GET("/me", profile.Get)
	protected.PATCH("/me", profile.Update)
	orders := handlers.NewOrderHandler(repositories.NewOrderRepository(db))
	routes.RegisterCustomerRoutes(protected, handlers.NewCartHandler(repositories.NewCartRepository(db)), orders)
	routes.RegisterWorkerRoutes(protected, orders)
	admin := routes.RegisterAdminRoutes(protected, orders, handlers.NewInventoryHandler(repositories.NewInventoryRepository(db)))
	admin.POST("/product-photos", handlers.NewProductPhotoHandler(photos).Upload)
	routes.RegisterAdminCatalog(admin, "/categories", handlers.NewAdminCategoryHandler(repositories.AdminCategories(db)))
	routes.RegisterAdminCatalog(admin, "/package-sizes", handlers.NewAdminPackageSizeHandler(repositories.AdminPackageSizes(db)))
	routes.RegisterAdminCatalog(admin, "/products", handlers.NewAdminProductHandler(repositories.AdminProducts(db), photos))
	routes.RegisterAdminCatalog(admin, "/product-variants", handlers.NewAdminProductVariantHandler(repositories.AdminProductVariants(db)))
	routes.RegisterAdminCatalog(admin, "/suppliers", handlers.NewAdminSupplierHandler(repositories.AdminSuppliers(db)))
}
