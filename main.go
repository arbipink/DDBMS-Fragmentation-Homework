package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"ticketing-api/internal/handler"
	"ticketing-api/internal/repository"
	"ticketing-api/internal/service"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	db, err := gorm.Open(postgres.Open(databaseDSN()), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("get database connection: %v", err)
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	api := handler.New(service.New(repository.New(db)))
	addr := ":" + env("APP_PORT", "8080")
	log.Printf("ticketing API listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, api))
}

func databaseDSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		env("DB_HOST", "localhost"),
		env("DB_PORT", "5432"),
		env("DB_USER", "postgres"),
		env("DB_PASSWORD", "ticketing_dev_only_change_me"),
		env("DB_NAME", "ticketing"),
		env("DB_SSLMODE", "disable"),
	)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
