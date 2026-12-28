package main

import (
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	_ "github.com/lib/pq"
)

func main() {
	dsn := os.Getenv("IOT_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("NEON_YOLO_DATABASE_URL")
	}
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("Missing DATABASE_URL or NEON_YOLO_DATABASE_URL or IOT_DATABASE_URL")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		log.Fatalf("db.Ping: %v", err)
	}

	dir := "migrations"
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Fatalf("read migrations dir: %v", err)
	}

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".sql" {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			log.Fatalf("open migration %s: %v", e.Name(), err)
		}
		sqlBytes, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			log.Fatalf("read migration %s: %v", e.Name(), err)
		}

		_, err = db.Exec(string(sqlBytes))
		if err != nil {
			log.Fatalf("exec %s failed: %v\nSQL=\n%s", e.Name(), err, string(sqlBytes))
		}
		fmt.Println("applied:", e.Name())
	}
	fmt.Println("migrations applied")
}
