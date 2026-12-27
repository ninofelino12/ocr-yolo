// main.go - Warehouse OCR API (schema yolo, table warehouse_ocr)
// Reads Neon connection from env (DATABASE_URL or NEON_YOLO_DATABASE_URL)
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
)

var db *sql.DB

func main() {
	dsn := os.Getenv("NEON_YOLO_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("Missing DATABASE_URL or NEON_YOLO_DATABASE_URL in env")
	}

	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("sql.Open: %v", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err = db.Ping(); err != nil {
		log.Fatalf("db.Ping: %v", err)
	}

	log.Println("Connected to Neon (yolo/warehouse_ocr)")

	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/ocr", ocrHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"status":"ok"}`)
}

func ocrHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		listOCR(w, r)
	case http.MethodPost:
		createOCR(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type OCRRecord struct {
	ID             int        `json:"id"`
	DocumentNumber *string    `json:"document_number"`
	DocumentDate   *string    `json:"document_date"`
	SupplierName   *string    `json:"supplier_name"`
	CustomerName   *string    `json:"customer_name"`
	VehicleNumber  *string    `json:"vehicle_number"`
	OCRText        *string    `json:"ocr_raw_text"`
	Status         string      `json:"status"`
	Notes          *string    `json:"notes"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

func listOCR(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT id, document_number, document_date, supplier_name,
		customer_name, vehicle_number, ocr_raw_text, status, notes, created_at, updated_at
		FROM yolo.warehouse_ocr ORDER BY created_at DESC`)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		log.Println("listOCR query error:", err)
		return
	}
	defer rows.Close()

	var records []OCRRecord
	for rows.Next() {
		var rec OCRRecord
		if err := rows.Scan(&rec.ID, &rec.DocumentNumber, &rec.DocumentDate,
			&rec.SupplierName, &rec.CustomerName, &rec.VehicleNumber,
			&rec.OCRText, &rec.Status, &rec.Notes, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			http.Error(w, "scan error", http.StatusInternalServerError)
			log.Println("listOCR scan error:", err)
			return
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		log.Println("listOCR rows error:", err)
		return
	}

	if records == nil {
		records = []OCRRecord{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(records)
}

type CreateOCRReq struct {
	DocumentNumber *string `json:"document_number"`
	DocumentDate   *string `json:"document_date"`
	SupplierName   *string `json:"supplier_name"`
	CustomerName   *string `json:"customer_name"`
	VehicleNumber  *string `json:"vehicle_number"`
	OCRText        *string `json:"ocr_raw_text"`
	Status         string   `json:"status"`
	Notes          *string `json:"notes"`
}

func createOCR(w http.ResponseWriter, r *http.Request) {
	var req CreateOCRReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	if req.Status == "" {
		req.Status = "draft"
	}

	var id int
	var createdAt, updatedAt time.Time
	err := db.QueryRow(
		`INSERT INTO yolo.warehouse_ocr (document_number, document_date, supplier_name,
			customer_name, vehicle_number, ocr_raw_text, status, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at`,
		req.DocumentNumber, req.DocumentDate, req.SupplierName,
		req.CustomerName, req.VehicleNumber, req.OCRText,
		req.Status, req.Notes,
	).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		http.Error(w, "insert error", http.StatusInternalServerError)
		log.Println("createOCR insert error:", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	resp := OCRRecord{
		ID:        id,
		Status:    req.Status,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	json.NewEncoder(w).Encode(resp)
}
