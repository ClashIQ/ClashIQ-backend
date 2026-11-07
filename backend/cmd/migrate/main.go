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

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		filePath := filepath.Join(migrationsDir, entry.Name())
		content, err := os.ReadFile(filePath)
		if err != nil {
			log.Fatalf("Failed to read migration file %s: %v", filePath, err)
		}

		log.Printf("Executing migration: %s", entry.Name())
		if _, err := pool.Exec(ctx, string(content)); err != nil {
			log.Fatalf("Migration execution failed for %s: %v", entry.Name(), err)
		}
		log.Printf("✓ Migration %s applied successfully!", entry.Name())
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
