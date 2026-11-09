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
	"github.com/examarena/backend/internal/battle"
	"github.com/examarena/backend/internal/config"
	"github.com/examarena/backend/internal/exam"
	"github.com/examarena/backend/internal/leaderboard"
	"github.com/examarena/backend/internal/matchmaking"
	"github.com/examarena/backend/internal/middleware"
	"github.com/examarena/backend/internal/practice"
	"github.com/examarena/backend/internal/question"
	"github.com/examarena/backend/internal/user"
	wsDomain "github.com/examarena/backend/internal/websocket"
	"github.com/examarena/backend/pkg/database"
	"github.com/examarena/backend/pkg/googleauth"
	"github.com/examarena/backend/pkg/jwt"
	"github.com/examarena/backend/pkg/notifier"
	"github.com/examarena/backend/pkg/redis"
	"github.com/examarena/backend/pkg/response"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
)

func main() {
	cfg := config.Load()
	log.Printf("Starting ExamArena API Server (Environment: %s)", cfg.Environment)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. PostgreSQL Connection Pool
	pgPool, err := database.NewPostgresPool(ctx, database.Config{
		URL:             cfg.DatabaseURL,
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
		log.Printf("⚠️ Warning: PostgreSQL connection failed: %v", err)
	} else {
		defer pgPool.Close()
		log.Println("✓ Connected to PostgreSQL successfully")
	}

	// 2. Redis Client
	redisClient, err := redis.NewClient(ctx, redis.Config{
		URL:      cfg.RedisURL,
		Host:     cfg.RedisHost,
		Port:     cfg.RedisPort,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
		UseTLS:   cfg.RedisTLS,
	})
	if err != nil {
		log.Printf("⚠️ Warning: Redis connection failed: %v", err)
	} else {
		defer redisClient.Close()
		log.Println("✓ Connected to Redis successfully")
	}

	// 3. Shared Security Managers & WebSocket Hub
	jwtManager := jwt.NewManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAccessExpiry, cfg.JWTRefreshExpiry)
	authMW := middleware.AuthMiddleware(jwtManager)

	wsHub := wsDomain.NewHub(redisClient)
	go wsHub.Run(context.Background())

	// 4. Repositories
	var (
		authHandler     *auth.Handler
		userHandler     *user.Handler
		examHandler     *exam.Handler
		questionHandler *question.Handler
		practiceHandler *practice.Handler
		matchHandler    *matchmaking.Handler
		battleHandler   *battle.Handler
		leadHandler     *leaderboard.Handler
		wsHandler       *wsDomain.Handler
	)

	if pgPool != nil {
		authRepo := auth.NewRepository(pgPool)
		userRepo := user.NewRepository(pgPool)
		examRepo := exam.NewRepository(pgPool)
		questionRepo := question.NewRepository(pgPool)
		practiceRepo := practice.NewRepository(pgPool, questionRepo)
		battleRepo := battle.NewRepository(pgPool)
		leadRepo := leaderboard.NewRepository(pgPool)

		// 5. Authoritative Battle Engine
		battleEngine := battle.NewBattleEngine(battleRepo, questionRepo, redisClient, wsHub.BroadcastToBattle)

		// 6. Matchmaking Engine
		matchCreator := func(ctx context.Context, examID uuid.UUID, mode string, p1, p2 uuid.UUID) (*uuid.UUID, error) {
			// Fetch current ratings for both players
			var r1, r2 int
			_ = pgPool.QueryRow(ctx, "SELECT COALESCE(rating, 1200) FROM user_ratings WHERE user_id = $1 AND exam_id = $2", p1, examID).Scan(&r1)
			_ = pgPool.QueryRow(ctx, "SELECT COALESCE(rating, 1200) FROM user_ratings WHERE user_id = $1 AND exam_id = $2", p2, examID).Scan(&r2)
			if r1 == 0 {
				r1 = 1200
			}
			if r2 == 0 {
				r2 = 1200
			}
			return battleEngine.CreateBattleRoom(ctx, examID, mode, p1, p2, r1, r2)
		}

		queueMgr := matchmaking.NewRedisQueueManager(redisClient)
		matcherEngine := matchmaking.NewMatcherEngine(queueMgr, matchCreator)
		matcherEngine.Start(context.Background())

		// Free Services: Email OTP & Google Sign-In (Web & Mobile)
		emailSender := notifier.NewEmailSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFromEmail)
		googleValidator := googleauth.NewValidator(cfg.GetAllowedGoogleClientIDs()...)

		authService := auth.NewService(auth.ServiceConfig{
			Repo:            authRepo,
			JWTManager:      jwtManager,
			EmailSender:     emailSender,
			GoogleValidator: googleValidator,
			RefreshExpiry:   cfg.JWTRefreshExpiry,
			OTPExpiry:       cfg.OTPExpiryDuration,
			OTPCooldown:     cfg.OTPCooldownDuration,
			EnableDevOTP:    cfg.EnableDevOTP,
			TestBypassOTP:   cfg.TestBypassOTP,
		})
		userService := user.NewService(userRepo, redisClient)
		examService := exam.NewService(examRepo)
		questionService := question.NewService(questionRepo)
		practiceService := practice.NewService(practiceRepo, questionRepo)
		matchService := matchmaking.NewService(pgPool, queueMgr, matcherEngine, matchCreator)
		battleService := battle.NewService(battleRepo)
		leadService := leaderboard.NewService(leadRepo)

		// Handlers
		authHandler = auth.NewHandler(authService)
		userHandler = user.NewHandler(userService)
		examHandler = exam.NewHandler(examService)
		questionHandler = question.NewHandler(questionService)
		practiceHandler = practice.NewHandler(practiceService)
		matchHandler = matchmaking.NewHandler(matchService)
		battleHandler = battle.NewHandler(battleService)
		leadHandler = leaderboard.NewHandler(leadService)
		wsHandler = wsDomain.NewHandler(wsHub, jwtManager, battleEngine)
	}

	// 7. Chi HTTP Router & Global Middleware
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

	// Health Check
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

	// WebSocket Endpoint
	if wsHandler != nil {
		r.Get("/ws", wsHandler.ServeWS)
	}

	// REST API v1 Routes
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
		if questionHandler != nil {
			api.Mount("/questions", questionHandler.Routes())
		}
		if practiceHandler != nil {
			api.Mount("/practice", practiceHandler.Routes(authMW))
		}
		if matchHandler != nil {
			api.Mount("/matchmaking", matchHandler.MatchmakingRoutes(authMW))
			api.Mount("/challenges", matchHandler.ChallengeRoutes(authMW))
		}
		if battleHandler != nil {
			api.Mount("/battles", battleHandler.Routes(authMW))
		}
		if leadHandler != nil {
			api.Mount("/leaderboards", leadHandler.LeaderboardRoutes())
			api.Mount("/analytics", leadHandler.AnalyticsRoutes(authMW))
		}
	})

	// 8. Start Server with Graceful Shutdown
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.AppPort),
		Handler:      r,
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  5 * time.Minute,
	}

	go func() {
		log.Printf("ExamArena API listening on port %s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server listen failed: %v", err)
		}
	}()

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
