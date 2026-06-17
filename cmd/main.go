package main

import (
	"fmt"
	"os"

	"github.com/gopal/go-auth-system/internal/cli"
	"github.com/gopal/go-auth-system/internal/database"
)

func main() {
	// Determine database path — can be overridden via env variable
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "/data/auth.db"
	}

	// Ensure the data directory exists
	if err := os.MkdirAll("/data", 0755); err != nil {
		// Fallback to current directory if /data isn't writable
		dbPath = "./auth.db"
	}

	// Initialise database connection and run migrations
	if err := database.Init(dbPath); err != nil {
		fmt.Fprintln(os.Stderr, "Failed to connect to database:", err)
		os.Exit(1)
	}

	// Start the interactive CLI
	cli.Run()
}
