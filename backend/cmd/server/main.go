package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/kirtanasridharan/deploypilot/internal/cache"
	"github.com/kirtanasridharan/deploypilot/internal/config"
	"github.com/kirtanasridharan/deploypilot/internal/handler"
	"github.com/kirtanasridharan/deploypilot/internal/middleware"
	mongorepo "github.com/kirtanasridharan/deploypilot/internal/repository/mongo"
	"github.com/kirtanasridharan/deploypilot/internal/repository/postgres"
	"github.com/kirtanasridharan/deploypilot/internal/service"
)

func main() {
	// ── Load Configuration ──────────────────────────────────────────
	cfg := config.Load()
	log.Println("Configuration loaded")

	// ── Connect to PostgreSQL ───────────────────────────────────────
	db, err := sql.Open("postgres", cfg.PostgresDSN())
	if err != nil {
		log.Fatalf("Failed to open PostgreSQL connection: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("Failed to ping PostgreSQL: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	// ── Connect to MongoDB ──────────────────────────────────────────
	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer mongoClient.Disconnect(context.Background())

	if err := mongoClient.Ping(ctx, nil); err != nil {
		log.Fatalf("Failed to ping MongoDB: %v", err)
	}
	mongoDB := mongoClient.Database(cfg.MongoDB)
	log.Println("Connected to MongoDB")

	// ── Connect to Redis ────────────────────────────────────────────
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr,
	})
	defer rdb.Close()

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to ping Redis: %v", err)
	}
	log.Println("Connected to Redis")

	// ── Initialize Layers ───────────────────────────────────────────
	// Repository layer (database access)
	userRepo := postgres.NewUserRepo(db)
	serviceRepo := postgres.NewServiceRepo(db)
	deploymentRepo := postgres.NewDeploymentRepo(db)
	logRepo := mongorepo.NewDeployLogRepo(mongoDB)

	// Cache layer (Redis + database for cache-aside)
	appCache := cache.New(rdb, db)

	// Service layer (business logic)
	authService := service.NewAuthService(userRepo, rdb, cfg.JWTSecret)
	deployService := service.NewDeployService(serviceRepo, deploymentRepo, logRepo, appCache)

	// Handler layer (HTTP request/response)
	authHandler := handler.NewAuthHandler(authService)
	deployHandler := handler.NewDeployHandler(deployService)
	dashboardHandler := handler.NewDashboardHandler(appCache)

	// ── Set Up Router ───────────────────────────────────────────────
	r := chi.NewRouter()

	// Global middleware (runs on every request)
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(middleware.CORS)

	// Health check — no auth required
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	// API routes
	r.Route("/api", func(r chi.Router) {
		// Public routes — no auth needed
		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)
		r.Post("/auth/refresh", authHandler.Refresh)

		// Protected routes — require valid JWT
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(authService))

			// Auth
			r.Get("/auth/me", authHandler.Me)

			// Services — everyone can view, admin can create/delete
			r.Get("/services", deployHandler.ListServices)
			r.Get("/services/{id}", deployHandler.GetService)
			r.With(middleware.RequireRole("admin")).Post("/services", deployHandler.CreateService)
			r.With(middleware.RequireRole("admin")).Delete("/services/{id}", deployHandler.DeleteService)

			// Deployments — admin+developer can trigger, everyone can view
			r.With(middleware.RequireRole("admin", "developer")).Post("/services/{id}/deploy", deployHandler.TriggerDeploy)
			r.Get("/services/{id}/deployments", deployHandler.ListDeployments)

			// Deploy logs — everyone can view
			r.Get("/deployments/{id}/logs", deployHandler.GetDeployLogs)

			// Dashboard — everyone can view aggregated stats
			r.Get("/dashboard/stats", dashboardHandler.GetStats)
		})
	})

	// ── Start Server with Graceful Shutdown ─────────────────────────
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.ServerPort),
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("Server starting on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}
