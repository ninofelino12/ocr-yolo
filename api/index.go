// api/index.go - Vercel Go entrypoint for OCR API
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

var db *sql.DB

func init() {
	dsn := os.Getenv("NEON_YOLO_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("Missing DATABASE_URL or NEON_YOLO_DATABASE_URL")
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

}

// Handler is the exported entrypoint required by the Vercel Go runtime.
func Handler(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case p == "/api/health":
		healthHandler(w, r)
	case p == "/api/ocr":
		ocrHandler(w, r)
	default:
		http.NotFound(w, r)
	}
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
