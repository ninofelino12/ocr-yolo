// cmd/dbinfo/main.go - print columns of yolo.warehouse_ocr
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

	rows, err := db.Query(`SELECT column_name, data_type, is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'yolo' AND table_name = 'warehouse_ocr'
		ORDER BY ordinal_position`)
	if err != nil {
		log.Fatalf("query columns: %v", err)
	}
	defer rows.Close()

	fmt.Printf("%-20s %-12s %s\n", "COLUMN", "TYPE", "NULLABLE")
	for rows.Next() {
		var name, dtype, nullable string
		if err := rows.Scan(&name, &dtype, &nullable); err != nil {
			log.Fatalf("scan: %v", err)
		}
		fmt.Printf("%-20s %-12s %s\n", name, dtype, nullable)
	}
	if err := rows.Err(); err != nil {
		log.Fatalf("rows error: %v", err)
	}
}
