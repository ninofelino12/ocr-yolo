// cmd/dbcreate/main.go - test creating a table in yolo schema
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	dsn := os.Getenv("NEON_YOLO_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("Missing DATABASE_URL or NEON_YOLO_DATABASE_URL")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	// Try creating a test table
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS yolo.test_create (id serial PRIMARY KEY)`)
	if err != nil {
		log.Fatalf("create test table failed: %v", err)
	}
	fmt.Println("test table created")

	// Drop it
	_, err = db.Exec(`DROP TABLE IF EXISTS yolo.test_create`)
	if err != nil {
		log.Fatalf("drop test table failed: %v", err)
	}
	fmt.Println("test table dropped")
}
