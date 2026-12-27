// cmd/dblist/main.go - list tables in yolo and public schemas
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

	rows, err := db.Query(`SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema IN ('yolo', 'public')
		ORDER BY table_schema, table_name`)
	if err != nil {
		log.Fatalf("query tables: %v", err)
	}
	defer rows.Close()

	fmt.Printf("%-12s %s\n", "SCHEMA", "TABLE")
	for rows.Next() {
		var schema, table string
		if err := rows.Scan(&schema, &table); err != nil {
			log.Fatalf("scan: %v", err)
		}
		fmt.Printf("%-12s %s\n", schema, table)
	}
	if err := rows.Err(); err != nil {
		log.Fatalf("rows error: %v", err)
	}
}
