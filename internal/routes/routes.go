package routes

import (
	"e-piket-be/internal/handlers"
	"e-piket-be/internal/middleware"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// SetupRoutes registers global middleware, API groupings, and handler bindings.
func SetupRoutes(app *fiber.App) {
	// Global middleware stack
	app.Use(helmet.New())
	app.Use(logger.New())
	app.Use(recover.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"Origin, Content-Type, Accept, Authorization, X-API-Key"},
		AllowMethods: []string{"GET, POST, PUT, DELETE, OPTIONS"},
	}))

	// Root service information endpoint
	app.Get("/", func(c fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"app":     "e-piket-be",
			"status":  "running",
			"version": "1.0.0",
		})
	})

	// Handlers initialization
	healthHandler := handlers.NewHealthHandler()
	authHandler := handlers.NewAuthHandler()
	userHandler := handlers.NewUserHandler()
	kehadiranGuruHandler := handlers.NewKehadiranGuruHandler()
	jamKosongHandler := handlers.NewJamKosongHandler()
	siswaHandler := handlers.NewSiswaHandler()

	// Launch background presence polling worker
	siswaHandler.StartBackgroundWorker()

	// Health diagnostics endpoint
	app.Get("/health", healthHandler.Check)

	// API v1 route grouping
	api := app.Group("/api/v1")

	// Public endpoints (secured via API Key)
	public := api.Group("/public")
	public.Get("/token", middleware.PresensiAPIKeyGuard(), authHandler.GetPublicDailyToken)

	// Authentication endpoints
	auth := api.Group("/auth")
	auth.Post("/login", middleware.LoginRateLimiter(), authHandler.Login)
	auth.Get("/me", middleware.JWTProtected(), authHandler.Me)

	// Page 1: Teacher attendance list
	api.Get("/kehadiran-guru", kehadiranGuruHandler.GetAll)

	// Page 1: Vacant class substitute assignments
	jamKosong := api.Group("/jam-kosong")
	jamKosong.Get("/", jamKosongHandler.GetAll)
	jamKosong.Get("/:id", jamKosongHandler.GetByID)
	jamKosong.Post("/", jamKosongHandler.Create)
	jamKosong.Put("/:id", jamKosongHandler.Update)
	jamKosong.Delete("/:id", jamKosongHandler.Delete)

	// Page 3: Student absence records
	siswa := api.Group("/siswa")
	siswa.Get("/", siswaHandler.GetAll)
	siswa.Post("/sync", siswaHandler.SyncManual)
	siswa.Put("/:id", siswaHandler.UpdateKeterangan)

	// User management endpoints
	users := api.Group("/users", middleware.JWTProtected())
	users.Get("/", userHandler.GetAll)
	users.Post("/", userHandler.Create)
}
