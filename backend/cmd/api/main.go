package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/examarena/backend/internal/auth"
	"github.com/examarena/backend/internal/config"
	"github.com/examarena/backend/internal/exam"
	"github.com/examarena/backend/internal/middleware"
	"github.com/examarena/backend/internal/user"
	"github.com/examarena/backend/pkg/database"
	"github.com/examarena/backend/pkg/jwt"
	"github.com/examarena/backend/pkg/redis"
	"github.com/examarena/backend/pkg/response"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	cfg := config.Load()

	log.Printf("Starting ExamArena API Server (Environment: %s)", cfg.Environment)

	// 1. Initialize PostgreSQL connection pool
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pgPool, err := database.NewPostgresPool(ctx, database.Config{
		Host:            cfg.DBHost,
		Port:            cfg.DBPort,
		User:            cfg.DBUser,
		Password:        cfg.DBPassword,
		DBName:          cfg.DBName,
		SSLMode:         cfg.DBSSLMode,
		MaxConns:        cfg.DBMaxConns,
		MinConns:        cfg.DBMinConns,
		MaxConnLifetime: 30 * time.Minute,
		MaxConnIdleTime: 5 * time.Minute,
	})
	if err != nil {
		log.Printf("⚠️ Warning: PostgreSQL connection failed: %v (continuing for mock/dev mode)", err)
	} else {
		defer pgPool.Close()
		log.Println("✓ Connected to PostgreSQL successfully")
	}

	// 2. Initialize Redis Client
	redisClient, err := redis.NewClient(ctx, redis.Config{
		Host:     cfg.RedisHost,
		Port:     cfg.RedisPort,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err != nil {
		log.Printf("⚠️ Warning: Redis connection failed: %v (matchmaking queues will degrade gracefully)", err)
	} else {
		defer redisClient.Close()
		log.Println("✓ Connected to Redis successfully")
	}

	// 3. Initialize Shared Security Managers
	jwtManager := jwt.NewManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAccessExpiry, cfg.JWTRefreshExpiry)
	authMW := middleware.AuthMiddleware(jwtManager)

	// 4. Wire Domains (Clean Architecture Dependency Injection)
	var (
		authHandler *auth.Handler
		userHandler *user.Handler
		examHandler *exam.Handler
	)

	if pgPool != nil {
		// Repositories
		authRepo := auth.NewRepository(pgPool)
		userRepo := user.NewRepository(pgPool)
		examRepo := exam.NewRepository(pgPool)

		// Services
		authService := auth.NewService(authRepo, jwtManager, cfg.JWTRefreshExpiry)
		userService := user.NewService(userRepo, redisClient)
		examService := exam.NewService(examRepo)

		// Handlers
		authHandler = auth.NewHandler(authService)
		userHandler = user.NewHandler(userService)
		examHandler = exam.NewHandler(examService)
	}

	// 5. Setup Router & Global Middleware
	r := chi.NewRouter()

	r.Use(chiMiddleware.Recoverer)
	r.Use(middleware.LoggerMiddleware)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// 6. Register Routes
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		status := map[string]interface{}{
			"status":      "ok",
			"timestamp":   time.Now().UTC().Format(time.RFC3339),
			"environment": cfg.Environment,
			"database":    pgPool != nil,
			"redis":       redisClient != nil,
		}
		response.JSON(w, http.StatusOK, status)
	})

	r.Route("/api/v1", func(api chi.Router) {
		if authHandler != nil {
			api.Mount("/auth", authHandler.Routes())
		}
		if userHandler != nil {
			api.Mount("/users", userHandler.Routes(authMW))
		}
		if examHandler != nil {
			api.Mount("/exams", examHandler.Routes())
		}
	})

	// 7. Start HTTP Server with Graceful Shutdown
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.AppPort),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("ExamArena API listening on port %s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server listen failed: %v", err)
		}
	}()

	// Listen for OS interrupt signals for graceful termination (Cloud Run SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server gracefully...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited properly.")
}
