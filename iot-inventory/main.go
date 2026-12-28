// main.go - IoT Inventory (OCR + Neon)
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
	candidates := []string{".env", "../.env"}
	for _, c := range candidates {
		data, err := os.ReadFile(c)
		if err != nil {
			continue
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
}

func dbDSN() string {
	for _, k := range []string{"IOT_DATABASE_URL", "NEON_YOLO_DATABASE_URL", "DATABASE_URL"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func main() {
	loadDotEnv()
	dsn := dbDSN()
	if dsn == "" {
		log.Fatal("Missing DATABASE_URL / NEON_YOLO_DATABASE_URL / IOT_DATABASE_URL in env")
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
	log.Println("Connected to Neon (iot/inventory)")

	http.Handle("/", staticHandler())
	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/projects", projectsHandler)
	http.HandleFunc("/api/projects/", projectsHandler)
	http.HandleFunc("/api/items", itemsHandler)
	http.HandleFunc("/api/items/", itemsHandler)
	http.HandleFunc("/api/ocr/models", modelsHandler)
	http.HandleFunc("/api/ocr/scan", geminiScanHandler)
	http.HandleFunc("/api/ocr/openrouter/models", openrouterModelsHandler)
	http.HandleFunc("/api/ocr/openrouter/scan", openrouterScanHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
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

// ---------- Gemini/OpenRouter OCR (copied) ----------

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
	orReq.Header.Set("HTTP-Referer", "https://iot-inventory.vercel.app")
	orReq.Header.Set("X-Title", "IoT Inventory")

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

// ---------- Projects ----------

type Project struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	PhotoBase64  *string   `json:"photo_base64"`
	FirmwareURL  *string   `json:"firmware_url"`
	YoloModel    *string   `json:"yolo_model"`
	Notes        *string   `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CreateProjectReq struct {
	Name         string  `json:"name"`
	Description  *string `json:"description"`
	PhotoBase64  *string `json:"photo_base64"`
	FirmwareURL  *string `json:"firmware_url"`
	YoloModel    *string `json:"yolo_model"`
	Notes        *string `json:"notes"`
}

func normalizeStrPtr(p **string) {
	if *p == nil {
		return
	}
	d := strings.TrimSpace(**p)
	if d == "" {
		*p = nil
	} else {
		*p = &d
	}
}

func normalizeProjectReq(req *CreateProjectReq) {
	normalizeStrPtr(&req.Description)
	normalizeStrPtr(&req.PhotoBase64)
	normalizeStrPtr(&req.FirmwareURL)
	normalizeStrPtr(&req.YoloModel)
	normalizeStrPtr(&req.Notes)
}

func projectsHandler(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/projects")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		switch r.Method {
		case http.MethodGet:
			listProjects(w, r)
		case http.MethodPost:
			createProject(w, r)
		default:
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	id, err := strconv.Atoi(rest)
	if err != nil || id <= 0 {
		writeJSONError(w, "invalid id", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		getProject(w, r, id)
	case http.MethodPut:
		updateProject(w, r, id)
	case http.MethodDelete:
		deleteProject(w, r, id)
	default:
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func listProjects(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT id, name, description, photo_base64, firmware_url, yolo_model, notes, created_at, updated_at FROM iot.projects ORDER BY created_at DESC`)
	if err != nil {
		log.Println("listProjects error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	projects := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.PhotoBase64, &p.FirmwareURL, &p.YoloModel, &p.Notes, &p.CreatedAt, &p.UpdatedAt); err != nil {
			log.Println("scan project error:", err)
			writeJSONError(w, "db error", http.StatusInternalServerError)
			return
		}
		projects = append(projects, p)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(projects)
}

func getProject(w http.ResponseWriter, r *http.Request, id int) {
	var p Project
	err := db.QueryRow(`SELECT id, name, description, photo_base64, firmware_url, yolo_model, notes, created_at, updated_at FROM iot.projects WHERE id=$1`, id).
		Scan(&p.ID, &p.Name, &p.Description, &p.PhotoBase64, &p.FirmwareURL, &p.YoloModel, &p.Notes, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		writeJSONError(w, "project tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("getProject error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func createProject(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectReq
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, "nama proyek wajib diisi", http.StatusBadRequest)
		return
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if d == "" {
			req.Description = nil
		} else {
			req.Description = &d
		}
	}
	normalizeProjectReq(&req)
	var p Project
	err := db.QueryRow(
		`INSERT INTO iot.projects (name, description, photo_base64, firmware_url, yolo_model, notes) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, name, description, photo_base64, firmware_url, yolo_model, notes, created_at, updated_at`,
		req.Name, req.Description, req.PhotoBase64, req.FirmwareURL, req.YoloModel, req.Notes,
	).Scan(&p.ID, &p.Name, &p.Description, &p.PhotoBase64, &p.FirmwareURL, &p.YoloModel, &p.Notes, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		log.Println("createProject error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

func updateProject(w http.ResponseWriter, r *http.Request, id int) {
	var req CreateProjectReq
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, "nama proyek wajib diisi", http.StatusBadRequest)
		return
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if d == "" {
			req.Description = nil
		} else {
			req.Description = &d
		}
	}
	normalizeProjectReq(&req)
	var p Project
	err := db.QueryRow(
		`UPDATE iot.projects SET name=$1, description=$2, photo_base64=$3, firmware_url=$4, yolo_model=$5, notes=$6, updated_at=now() WHERE id=$7 RETURNING id, name, description, photo_base64, firmware_url, yolo_model, notes, created_at, updated_at`,
		req.Name, req.Description, req.PhotoBase64, req.FirmwareURL, req.YoloModel, req.Notes, id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.PhotoBase64, &p.FirmwareURL, &p.YoloModel, &p.Notes, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		writeJSONError(w, "project tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("updateProject error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func deleteProject(w http.ResponseWriter, r *http.Request, id int) {
	res, err := db.Exec(`DELETE FROM iot.projects WHERE id=$1`, id)
	if err != nil {
		log.Println("deleteProject error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeJSONError(w, "project tidak ditemukan", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"deleted": true, "id": id})
}

// ---------- Items ----------

type Item struct {
	ID          int       `json:"id"`
	ProjectID   *int      `json:"project_id"`
	Name        string    `json:"name"`
	Category    *string   `json:"category"`
	Quantity    int       `json:"quantity"`
	Unit        *string   `json:"unit"`
	SKU         *string   `json:"sku"`
	Notes       *string   `json:"notes"`
	OCRText     *string   `json:"ocr_raw_text"`
	PhotoBase64 *string   `json:"photo_base64"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateItemReq struct {
	ProjectID   *int    `json:"project_id"`
	Name        string  `json:"name"`
	Category    *string `json:"category"`
	Quantity    *int    `json:"quantity"`
	Unit        *string `json:"unit"`
	SKU         *string `json:"sku"`
	Notes       *string `json:"notes"`
	OCRText     *string `json:"ocr_raw_text"`
	PhotoBase64 *string `json:"photo_base64"`
	Status      string  `json:"status"`
}

func itemsHandler(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/items")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		switch r.Method {
		case http.MethodGet:
			listItems(w, r)
		case http.MethodPost:
			createItem(w, r)
		default:
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	id, err := strconv.Atoi(rest)
	if err != nil || id <= 0 {
		writeJSONError(w, "invalid id", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		getItem(w, r, id)
	case http.MethodPut:
		updateItem(w, r, id)
	case http.MethodDelete:
		deleteItem(w, r, id)
	default:
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func scanItem(row *sql.Row) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.ProjectID, &it.Name, &it.Category, &it.Quantity, &it.Unit, &it.SKU, &it.Notes, &it.OCRText, &it.PhotoBase64, &it.Status, &it.CreatedAt, &it.UpdatedAt)
	return it, err
}

const itemCols = `id, project_id, name, category, quantity, unit, sku, notes, ocr_raw_text, photo_base64, status, created_at, updated_at`
const itemTable = `iot.inventory_items`
const itemSelectCols = itemCols + ` FROM ` + itemTable

func listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pid := q.Get("project_id")
	var rows *sql.Rows
	var err error
	if pid != "" {
		rows, err = db.Query(`SELECT `+itemSelectCols+` WHERE project_id=$1 ORDER BY created_at DESC`, pid)
	} else {
		rows, err = db.Query(`SELECT ` + itemSelectCols + ` ORDER BY created_at DESC`)
	}
	if err != nil {
		log.Println("listItems error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.Name, &it.Category, &it.Quantity, &it.Unit, &it.SKU, &it.Notes, &it.OCRText, &it.PhotoBase64, &it.Status, &it.CreatedAt, &it.UpdatedAt); err != nil {
			log.Println("scan item error:", err)
			writeJSONError(w, "db error", http.StatusInternalServerError)
			return
		}
		items = append(items, it)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func getItem(w http.ResponseWriter, r *http.Request, id int) {
	row := db.QueryRow(`SELECT `+itemSelectCols+` WHERE id=$1`, id)
	it, err := scanItem(row)
	if err == sql.ErrNoRows {
		writeJSONError(w, "item tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("getItem error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(it)
}

func normalizeItemReq(req *CreateItemReq) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Quantity == nil {
		q := 0
		req.Quantity = &q
	}
	if req.Status == "" {
		req.Status = "draft"
	}
	for _, p := range []*string{req.Category, req.Unit, req.SKU, req.Notes, req.OCRText, req.PhotoBase64} {
		if p != nil {
			d := strings.TrimSpace(*p)
			if d == "" {
				*p = ""
			} else {
				*p = d
			}
		}
	}
	// convert empty strings to nil for nullable columns
	if req.Category != nil && *req.Category == "" {
		req.Category = nil
	}
	if req.Unit != nil && *req.Unit == "" {
		req.Unit = nil
	}
	if req.SKU != nil && *req.SKU == "" {
		req.SKU = nil
	}
	if req.Notes != nil && *req.Notes == "" {
		req.Notes = nil
	}
	if req.OCRText != nil && *req.OCRText == "" {
		req.OCRText = nil
	}
	if req.PhotoBase64 != nil && *req.PhotoBase64 == "" {
		req.PhotoBase64 = nil
	}
}

func createItem(w http.ResponseWriter, r *http.Request) {
	var req CreateItemReq
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSONError(w, "nama item wajib diisi", http.StatusBadRequest)
		return
	}
	normalizeItemReq(&req)
	qty := 0
	if req.Quantity != nil {
		qty = *req.Quantity
	}
	var it Item
	err := db.QueryRow(
		`INSERT INTO iot.inventory_items (project_id, name, category, quantity, unit, sku, notes, ocr_raw_text, photo_base64, status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+itemCols,
		req.ProjectID, req.Name, req.Category, qty, req.Unit, req.SKU, req.Notes, req.OCRText, req.PhotoBase64, req.Status,
	).Scan(&it.ID, &it.ProjectID, &it.Name, &it.Category, &it.Quantity, &it.Unit, &it.SKU, &it.Notes, &it.OCRText, &it.PhotoBase64, &it.Status, &it.CreatedAt, &it.UpdatedAt)
	if err != nil {
		log.Println("createItem error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(it)
}

func updateItem(w http.ResponseWriter, r *http.Request, id int) {
	var req CreateItemReq
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "invalid json", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSONError(w, "nama item wajib diisi", http.StatusBadRequest)
		return
	}
	normalizeItemReq(&req)
	qty := 0
	if req.Quantity != nil {
		qty = *req.Quantity
	}
	var it Item
	err := db.QueryRow(
		`UPDATE iot.inventory_items SET project_id=$1, name=$2, category=$3, quantity=$4, unit=$5, sku=$6, notes=$7, ocr_raw_text=$8, photo_base64=$9, status=$10, updated_at=now()
		 WHERE id=$11 RETURNING `+itemCols,
		req.ProjectID, req.Name, req.Category, qty, req.Unit, req.SKU, req.Notes, req.OCRText, req.PhotoBase64, req.Status, id,
	).Scan(&it.ID, &it.ProjectID, &it.Name, &it.Category, &it.Quantity, &it.Unit, &it.SKU, &it.Notes, &it.OCRText, &it.PhotoBase64, &it.Status, &it.CreatedAt, &it.UpdatedAt)
	if err == sql.ErrNoRows {
		writeJSONError(w, "item tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("updateItem error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(it)
}

func deleteItem(w http.ResponseWriter, r *http.Request, id int) {
	res, err := db.Exec(`DELETE FROM iot.inventory_items WHERE id=$1`, id)
	if err != nil {
		log.Println("deleteItem error:", err)
		writeJSONError(w, "db error", http.StatusInternalServerError)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeJSONError(w, "item tidak ditemukan", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"deleted": true, "id": id})
}

// keep pq import used
var _ = pq.Error{}
