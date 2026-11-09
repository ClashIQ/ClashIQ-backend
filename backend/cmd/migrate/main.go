package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/examarena/backend/internal/config"
	"github.com/examarena/backend/pkg/database"
)

func main() {
	cfg := config.Load()
	log.Println("Starting Database Migration Runner...")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := database.NewPostgresPool(ctx, database.Config{
		URL:      cfg.DatabaseURL,
		Host:     cfg.DBHost,
		Port:     cfg.DBPort,
		User:     cfg.DBUser,
		Password: cfg.DBPassword,
		DBName:   cfg.DBName,
		SSLMode:  cfg.DBSSLMode,
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	// Locate migrations directory
	migrationsDir := filepath.Join("..", "database", "migrations")
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		migrationsDir = filepath.Join("database", "migrations")
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Fatalf("Failed to read migrations directory at %s: %v", migrationsDir, err)
	}

	// Create schema_migrations tracking table if it doesn't exist
	createMigrationsTable := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`
	if _, err := pool.Exec(ctx, createMigrationsTable); err != nil {
		log.Fatalf("Failed to initialize schema_migrations table: %v", err)
	}

	// Check if initial schema was already applied historically
	var usersTableExists bool
	_ = pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'users')").Scan(&usersTableExists)
	if usersTableExists {
		_, _ = pool.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ('001_initial_schema.sql') ON CONFLICT DO NOTHING")
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		version := entry.Name()
		var alreadyApplied bool
		err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version).Scan(&alreadyApplied)
		if err == nil && alreadyApplied {
			log.Printf("• Migration %s is already applied, skipping.", version)
			continue
		}

		filePath := filepath.Join(migrationsDir, version)
		content, err := os.ReadFile(filePath)
		if err != nil {
			log.Fatalf("Failed to read migration file %s: %v", filePath, err)
		}

		log.Printf("Executing migration: %s", version)
		tx, err := pool.Begin(ctx)
		if err != nil {
			log.Fatalf("Failed to start transaction for %s: %v", version, err)
		}

		if _, err := tx.Exec(ctx, string(content)); err != nil {
			tx.Rollback(ctx)
			log.Fatalf("Migration execution failed for %s: %v", version, err)
		}

		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
			tx.Rollback(ctx)
			log.Fatalf("Failed to record migration %s in schema_migrations: %v", version, err)
		}

		if err := tx.Commit(ctx); err != nil {
			log.Fatalf("Failed to commit migration %s: %v", version, err)
		}

		log.Printf("✓ Migration %s applied successfully!", version)
	}

	// Seed Standard Indian Government Examinations
	seedQuery := `
		INSERT INTO exams (name, category, description, status)
		VALUES 
			('SSC CGL', 'SSC', 'Staff Selection Commission - Combined Graduate Level', 'ACTIVE'),
			('SSC CHSL', 'SSC', 'Staff Selection Commission - Combined Higher Secondary Level', 'ACTIVE'),
			('SSC MTS', 'SSC', 'Staff Selection Commission - Multi-Tasking Staff', 'ACTIVE'),
			('RRB NTPC', 'Railway', 'Railway Recruitment Board - Non-Technical Popular Categories', 'ACTIVE'),
			('RRB Group D', 'Railway', 'Railway Recruitment Board - Level 1 Posts', 'ACTIVE'),
			('IBPS PO', 'Banking', 'Institute of Banking Personnel Selection - Probationary Officer', 'ACTIVE'),
			('SBI PO', 'Banking', 'State Bank of India - Probationary Officer', 'ACTIVE'),
			('KPSC KAS', 'State Government', 'Karnataka Public Service Commission - Administrative Services', 'ACTIVE')
		ON CONFLICT DO NOTHING;
	`
	if _, err := pool.Exec(ctx, seedQuery); err != nil {
		log.Printf("Seed exams notice: %v", err)
	} else {
		log.Println("✓ Default target exams seeded successfully!")
	}

	fmt.Println("All migrations and initial seeds completed successfully.")
}
