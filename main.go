// main.go - Warehouse OCR API (schema yolo, table warehouse_ocr)
// Reads Neon connection from env (DATABASE_URL or NEON_YOLO_DATABASE_URL)
package main

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed web
var webFiles embed.FS

var db *sql.DB

func loadDotEnv() {
	data, err := os.ReadFile(".env")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

func main() {
	loadDotEnv()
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

	http.Handle("/", staticHandler())
	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/ocr", ocrHandler)
	http.HandleFunc("/api/ocr/models", modelsHandler)
	http.HandleFunc("/api/ocr/scan", geminiScanHandler)
	http.HandleFunc("/api/ocr/openrouter/models", openrouterModelsHandler)
	http.HandleFunc("/api/ocr/openrouter/scan", openrouterScanHandler)
	http.HandleFunc("/api/parsers", parsersHandler)
	http.HandleFunc("/api/parsers/", parsersHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("embed web: %v", err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// ---------- Gemini OCR ----------

const (
	geminiBase         = "https://generativelanguage.googleapis.com/v1beta"
	geminiDefaultModel = "gemini-3.5-flash-lite"
	geminiOCRPrompt    = "Extract all text from this document image. Preserve the original line breaks and layout as much as possible. Return only the extracted text without any explanation or markdown."

	openrouterBase         = "https://openrouter.ai/api/v1"
	openrouterDefaultModel = "google/gemini-3.5-flash"
)

var (
	openrouterFallbackModels = []string{"google/gemini-3.5-flash", "google/gemini-3.5-flash-lite", "google/gemma-4-31b-it:free"}
	openrouterModelNameRe    = regexp.MustCompile(`^[A-Za-z0-9._:/-]+$`)
)

var (
	geminiFallbackModels = []string{"gemini-3.5-flash-lite", "gemini-3.5-flash", "gemini-3-flash-preview"}
	modelNameRe          = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	geminiClient         = &http.Client{Timeout: 90 * time.Second}
)

func geminiKey() string {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		key = os.Getenv("GOOGLE_API_KEY")
	}
	return key
}

func openrouterKey() string {
	key := os.Getenv("OPENROUTER_API_KEY")
	if key == "" {
		key = os.Getenv("OPENROUTER_KEY")
	}
	return key
}

func writeJSONError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func fetchGeminiModels(ctx context.Context, key string) ([]string, error) {
	var models []string
	pageToken := ""
	for page := 0; page < 5; page++ {
		u := geminiBase + "/models?pageSize=1000"
		if pageToken != "" {
			u += "&pageToken=" + url.QueryEscape(pageToken)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("x-goog-api-key", key)
		res, err := geminiClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		var payload struct {
			Models []struct {
				Name                       string   `json:"name"`
				SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		for _, m := range payload.Models {
			name := strings.TrimPrefix(m.Name, "models/")
			if !strings.Contains(strings.ToLower(name), "gemini") {
				continue
			}
			supports := false
			for _, method := range m.SupportedGenerationMethods {
				if method == "generateContent" {
					supports = true
					break
				}
			}
			if supports {
				models = append(models, name)
			}
		}
		if payload.NextPageToken == "" {
			break
		}
		pageToken = payload.NextPageToken
	}
	sort.Strings(models)
	return models, nil
}

func fetchOpenRouterModels(ctx context.Context, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openrouterBase+"/models", nil)
	if err != nil {
		return nil, err
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := geminiClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var payload struct {
		Data []struct {
			ID           string `json:"id"`
			Architecture struct {
				InputModalities []string `json:"input_modalities"`
			} `json:"architecture"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	var models []string
	for _, m := range payload.Data {
		if m.ID == "" {
			continue
		}
		hasImage := false
		for _, mod := range m.Architecture.InputModalities {
			if mod == "image" {
				hasImage = true
				break
			}
		}
		if !hasImage {
			continue
		}
		models = append(models, m.ID)
	}
	sort.Strings(models)
	return models, nil
}

func openrouterModelsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	key := openrouterKey()
	resp := map[string]any{
		"configured": key != "",
		"models":     openrouterFallbackModels,
	}
	if key != "" {
		models, err := fetchOpenRouterModels(r.Context(), key)
		if err != nil {
			log.Println("list OpenRouter models error:", err)
		} else if len(models) > 0 {
			resp["models"] = models
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func openrouterScanHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	key := openrouterKey()
	if key == "" {
		writeJSONError(w, "OPENROUTER_API_KEY belum diset di server", http.StatusServiceUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	var req geminiScanReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}

	model := strings.TrimPrefix(strings.TrimSpace(req.Model), "models/")
	if model == "" {
		model = openrouterDefaultModel
	}
	if !openrouterModelNameRe.MatchString(model) {
		writeJSONError(w, "invalid model", http.StatusBadRequest)
		return
	}
	if req.MimeType == "" {
		req.MimeType = "image/jpeg"
	}
	data := req.ImageBase64
	if strings.HasPrefix(data, "data:") {
		if i := strings.Index(data, ","); i > 0 {
			data = data[i+1:]
		}
	}
	if data == "" {
		writeJSONError(w, "image_base64 kosong", http.StatusBadRequest)
		return
	}

	dataURL := "data:" + req.MimeType + ";base64," + data
	bodyMap := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{"type": "text", "text": geminiOCRPrompt},
					{"type": "image_url", "image_url": map[string]string{"url": dataURL}},
				},
			},
		},
		"max_tokens": 4096,
	}
	b, _ := json.Marshal(bodyMap)
	orReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, openrouterBase+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		writeJSONError(w, "request error", http.StatusInternalServerError)
		return
	}
	orReq.Header.Set("Authorization", "Bearer "+key)
	orReq.Header.Set("Content-Type", "application/json")
	orReq.Header.Set("HTTP-Referer", "https://ocr-yolo.vercel.app")
	orReq.Header.Set("X-Title", "Warehouse OCR")

	res, err := geminiClient.Do(orReq)
	if err != nil {
		writeJSONError(w, "upstream error: "+err.Error(), http.StatusBadGateway)
		return
	}
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg := string(respBody)
		if len(msg) > 500 {
			msg = msg[:500]
		}
		writeJSONError(w, "OpenRouter error: "+msg, http.StatusBadGateway)
		return
	}

	var payload struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &payload); err != nil {
		writeJSONError(w, "invalid upstream response", http.StatusBadGateway)
		return
	}
	if len(payload.Choices) == 0 {
		writeJSONError(w, "tidak ada hasil", http.StatusBadGateway)
		return
	}
	text := extractOpenRouterContent(payload.Choices[0].Message.Content)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"text": text, "model": model})
}

func extractOpenRouterContent(raw json.RawMessage) string {
	// content can be string or array of parts
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Type == "text" {
				b.WriteString(p.Text)
			}
		}
		return strings.TrimSpace(b.String())
	}
	return ""
}

func modelsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	key := geminiKey()
	resp := map[string]any{
		"configured": key != "",
		"models":     geminiFallbackModels,
	}
	if key != "" {
		models, err := fetchGeminiModels(r.Context(), key)
		if err != nil {
			log.Println("list Gemini models error:", err)
		} else if len(models) > 0 {
			resp["models"] = models
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

type geminiScanReq struct {
	Model       string `json:"model"`
	ImageBase64 string `json:"image_base64"`
	MimeType    string `json:"mime_type"`
}

func geminiScanHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	key := geminiKey()
	if key == "" {
		writeJSONError(w, "GEMINI_API_KEY belum diset di server", http.StatusServiceUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	var req geminiScanReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}

	model := strings.TrimPrefix(strings.TrimSpace(req.Model), "models/")
	if model == "" {
		model = geminiDefaultModel
	}
	if !modelNameRe.MatchString(model) {
		writeJSONError(w, "invalid model", http.StatusBadRequest)
		return
	}
	if req.MimeType == "" {
		req.MimeType = "image/jpeg"
	}
	data := req.ImageBase64
	if strings.HasPrefix(data, "data:") {
		if i := strings.Index(data, ","); i > 0 {
			data = data[i+1:]
		}
	}
	if data == "" {
		writeJSONError(w, "image_base64 kosong", http.StatusBadRequest)
		return
	}
	if _, err := base64.StdEncoding.DecodeString(data); err != nil {
		writeJSONError(w, "image_base64 tidak valid", http.StatusBadRequest)
		return
	}

	payload := map[string]any{
		"contents": []any{map[string]any{
			"parts": []any{
				map[string]any{"inline_data": map[string]any{"mime_type": req.MimeType, "data": data}},
				map[string]any{"text": geminiOCRPrompt},
			},
		}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		writeJSONError(w, "gagal membuat request", http.StatusInternalServerError)
		return
	}

	endpoint := geminiBase + "/models/" + model + ":generateContent"
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		writeJSONError(w, "gagal membuat request", http.StatusInternalServerError)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", key)

	res, err := geminiClient.Do(httpReq)
	if err != nil {
		log.Println("Gemini request error:", err)
		writeJSONError(w, "gagal menghubungi Gemini", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))

	if res.StatusCode != http.StatusOK {
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(respBody, &apiErr)
		msg := apiErr.Error.Message
		if msg == "" {
			msg = fmt.Sprintf("Gemini error HTTP %d", res.StatusCode)
		}
		log.Println("Gemini API error:", res.StatusCode, msg)
		code := http.StatusBadGateway
		if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusForbidden ||
			res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusTooManyRequests {
			code = res.StatusCode
		}
		writeJSONError(w, msg, code)
		return
	}

	var gresp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &gresp); err != nil {
		writeJSONError(w, "respons Gemini tidak valid", http.StatusBadGateway)
		return
	}
	var sb strings.Builder
	for _, c := range gresp.Candidates {
		for _, p := range c.Content.Parts {
			sb.WriteString(p.Text)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"text":  strings.TrimSpace(sb.String()),
		"model": model,
	})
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
	ID             int       `json:"id"`
	DocumentNumber *string   `json:"document_number"`
	DocumentDate   *string   `json:"document_date"`
	SupplierName   *string   `json:"supplier_name"`
	CustomerName   *string   `json:"customer_name"`
	VehicleNumber  *string   `json:"vehicle_number"`
	OCRText        *string   `json:"ocr_raw_text"`
	Status         string    `json:"status"`
	Notes          *string   `json:"notes"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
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
	Status         string  `json:"status"`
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

// ---------- Parser schema CRUD ----------

type ParserRecord struct {
	ID          int             `json:"id"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type ParserReq struct {
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

func parsersHandler(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/parsers")
	if rest == "" || rest == "/" {
		switch r.Method {
		case http.MethodGet:
			listParsers(w, r)
		case http.MethodPost:
			createParser(w, r)
		default:
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	id, err := strconv.Atoi(strings.Trim(rest, "/"))
	if err != nil || id <= 0 {
		writeJSONError(w, "invalid id", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		getParser(w, r, id)
	case http.MethodPut:
		updateParser(w, r, id)
	case http.MethodDelete:
		deleteParser(w, r, id)
	default:
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func decodeParserReq(w http.ResponseWriter, r *http.Request) (ParserReq, bool) {
	var req ParserReq
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, "nama parser wajib diisi", http.StatusBadRequest)
		return req, false
	}
	schema := bytes.TrimSpace(req.Schema)
	if len(schema) == 0 || !json.Valid(schema) {
		writeJSONError(w, "schema harus JSON yang valid", http.StatusBadRequest)
		return req, false
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if d == "" {
			req.Description = nil
		} else {
			req.Description = &d
		}
	}
	return req, true
}

const parserSelectCols = `id, name, description, schema, created_at, updated_at FROM yolo.ocr_parsers`

func listParsers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT ` + parserSelectCols + ` ORDER BY name ASC`)
	if err != nil {
		log.Println("listParsers query error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	parsers := []ParserRecord{}
	for rows.Next() {
		var rec ParserRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Schema, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			log.Println("listParsers scan error:", err)
			writeJSONError(w, "db error", http.StatusInternalServerError)
			return
		}
		parsers = append(parsers, rec)
	}
	if err := rows.Err(); err != nil {
		log.Println("listParsers rows error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(parsers)
}

func getParser(w http.ResponseWriter, r *http.Request, id int) {
	var rec ParserRecord
	err := db.QueryRow(`SELECT `+parserSelectCols+` WHERE id = $1`, id).
		Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Schema, &rec.CreatedAt, &rec.UpdatedAt)
	if err == sql.ErrNoRows {
		writeJSONError(w, "parser tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("getParser error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rec)
}

func parserWriteError(w http.ResponseWriter, err error) {
	if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
		writeJSONError(w, "nama parser sudah dipakai", http.StatusConflict)
		return
	}
	log.Println("parser write error:", err)
	writeJSONError(w, "db error", http.StatusInternalServerError)
}

func createParser(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeParserReq(w, r)
	if !ok {
		return
	}
	var rec ParserRecord
	err := db.QueryRow(
		`INSERT INTO yolo.ocr_parsers (name, description, schema)
		 VALUES ($1, $2, $3::jsonb)
		 RETURNING id, name, description, schema, created_at, updated_at`,
		req.Name, req.Description, string(req.Schema),
	).Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Schema, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		parserWriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(rec)
}

func updateParser(w http.ResponseWriter, r *http.Request, id int) {
	req, ok := decodeParserReq(w, r)
	if !ok {
		return
	}
	var rec ParserRecord
	err := db.QueryRow(
		`UPDATE yolo.ocr_parsers
		 SET name = $1, description = $2, schema = $3::jsonb, updated_at = now()
		 WHERE id = $4
		 RETURNING id, name, description, schema, created_at, updated_at`,
		req.Name, req.Description, string(req.Schema), id,
	).Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Schema, &rec.CreatedAt, &rec.UpdatedAt)
	if err == sql.ErrNoRows {
		writeJSONError(w, "parser tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		parserWriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rec)
}

func deleteParser(w http.ResponseWriter, r *http.Request, id int) {
	res, err := db.Exec(`DELETE FROM yolo.ocr_parsers WHERE id = $1`, id)
	if err != nil {
		log.Println("deleteParser error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeJSONError(w, "parser tidak ditemukan", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"deleted": true, "id": id})
}
