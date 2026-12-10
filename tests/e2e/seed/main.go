// Ce binaire prépare uniquement la base temporaire des scénarios Playwright.
package main

import (
	"context"
	"log"
	"os"

	"github.com/alexandrebouttierdev/supportaps/internal/database"
	"github.com/alexandrebouttierdev/supportaps/internal/server"
)

func main() {
	path, password := os.Getenv("DATABASE_PATH"), os.Getenv("SUPPORTOPS_TEST_PASSWORD")
	if path == "" || password == "" || os.Getenv("APP_ENV") != "development" {
		log.Fatal("configuration du test incomplète")
	}
	db, err := database.Open(context.Background(), path)
	if err != nil {
		log.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := server.Bootstrap(db, "e2e@example.org", password); err != nil {
		log.Fatal(err)
	}
}
