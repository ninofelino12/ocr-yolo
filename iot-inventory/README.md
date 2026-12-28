# IoT Inventory (OCR + Neon)

Aplikasi terpisah untuk mengelola inventaris kebutuhan project IoT. Memakai OCR (Gemini/OpenRouter/Tesseract) dan Neon PostgreSQL.

## Persiapan

1. Salin `.env.example` menjadi `.env`.
2. Isi `DATABASE_URL` / `NEON_YOLO_DATABASE_URL` / `IOT_DATABASE_URL` dengan connection string Neon.
3. (Opsional) isi `GEMINI_API_KEY` dan `OPENROUTER_API_KEY`.

## Menjalankan Migration

```bash
go build -o cmd/dbup/dbup ./cmd/dbup
env -i DATABASE_URL="$DATABASE_URL" ./cmd/dbup/dbup
```

## Menjalankan Server

```bash
go build -o iot-inventory .
./iot-inventory
```

Server mendengarkan port `PORT` (default 8090). Buka `/` di browser.

## API

- `GET /api/health`
- `GET/POST /api/projects`, `GET/PUT/DELETE /api/projects/{id}`
- `GET/POST /api/items`, `GET/PUT/DELETE /api/items/{id}` (filter `?project_id=`)
- `GET /api/ocr/models`, `POST /api/ocr/scan`
- `GET /api/ocr/openrouter/models`, `POST /api/ocr/openrouter/scan`
