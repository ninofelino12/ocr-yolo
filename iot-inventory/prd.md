# PRD: IoT Inventory (OCR + Neon)

**Versi:** 1.0  
**Status:** Aktif  
**Platform:** Web app (Go backend + HTML/JS frontend)  
**Backend:** Go (net/http, `github.com/lib/pq`)  
**Database:** Neon PostgreSQL — schema `iot`, tabel `projects`, `inventory_items`  
**Hosting:** Vercel (mode server Go, `main.go` mendengarkan `PORT`)  

## 1. Ringkasan Produk

IoT Inventory adalah aplikasi terpisah (subfolder `iot-inventory`) untuk mengelola inventaris kebutuhan project IoT. Aplikasi ini memakai OCR (Gemini, OpenRouter, atau Tesseract di perangkat) untuk membaca label/komponen dan menyimpan hasilnya ke Neon PostgreSQL bersama data proyek dan item inventaris.

## 2. Tujuan

1. Mencatat proyek IoT dan item inventaris (komponen, sensor, aktuator, dll.) secara terpusat.
2. Mempercepat input item dengan OCR dari foto label/komponen.
3. Menyimpan data ke Neon PostgreSQL melalui API sederhana.
4. Konfigurasi database dan API key dari environment variable, bukan dari file yang di-commit.

## 3. Ruang Lingkup

### 3.1 MVP (sudah diimplementasikan)

- Server Go dengan health check dan CRUD proyek/item.
- Koneksi ke Neon PostgreSQL lewat `IOT_DATABASE_URL`, `NEON_YOLO_DATABASE_URL`, atau `DATABASE_URL`.
- Migration SQL untuk membuat schema `iot` dan tabel `projects`, `inventory_items`.
- OCR gambar via Gemini dan OpenRouter di server, serta Tesseract di perangkat.
- Web UI untuk proyek, inventaris, dan scan OCR.

### 3.2 Di luar MVP

- Update dan hapus data OCR via API (sudah ada hapus item/proyek, belum ada update parsial).
- Unggah file gambar dan proses OCR di server.
- Autentikasi dan otorisasi.
- Laporan stok dan notifikasi stok rendah.
- Integrasi dengan project warehouse-ocr (sinkron data).

## 4. Data dan Model

### 4.1 Schema dan Tabel

- **Schema:** `iot`
- **Tabel:** `projects`, `inventory_items`
- **Migration:** `migrations/001_create_iot_inventory.sql`

### 4.2 Kolom `iot.projects`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | serial | Primary key |
| `name` | text | Nama proyek (wajib) |
| `description` | text | Deskripsi (opsional) |
| `photo_base64` | text | Foto proyek dalam base64 (opsional) |
| `firmware_url` | text | Alamat GitHub firmware (opsional) |
| `yolo_model` | text | Nama model YOLO yang dipakai (opsional) |
| `notes` | text | Keterangan, bisa diisi via OCR (opsional) |
| `created_at` | timestamptz | Waktu dibuat (default `now()`) |
| `updated_at` | timestamptz | Waktu diubah (default `now()`) |

### 4.3 Kolom `iot.inventory_items`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | serial | Primary key |
| `project_id` | int | FK ke `iot.projects(id)` (ON DELETE CASCADE), boleh null |
| `name` | text | Nama item (wajib) |
| `category` | text | Kategori item (opsional) |
| `quantity` | int | Jumlah (default 0) |
| `unit` | text | Satuan (opsional) |
| `sku` | text | Kode SKU (opsional) |
| `notes` | text | Catatan (opsional) |
| `ocr_raw_text` | text | Teks OCR mentah (opsional) |
| `photo_base64` | text | Foto item dalam base64 (opsional) |
| `status` | text | `draft`, `needs_review`, atau `validated` (default `draft`) |
| `created_at` | timestamptz | Waktu dibuat (default `now()`) |
| `updated_at` | timestamptz | Waktu diubah (default `now()`) |

Index: `idx_iot_inventory_project` pada `project_id`, `idx_iot_inventory_status` pada `status`.

## 5. Konfigurasi

- `IOT_DATABASE_URL` — connection string Neon utama (opsional).
- `NEON_YOLO_DATABASE_URL` — fallback.
- `DATABASE_URL` — fallback terakhir.
- `GEMINI_API_KEY` — API key Gemini (fallback `GOOGLE_API_KEY`).
- `OPENROUTER_API_KEY` — API key OpenRouter (fallback `OPENROUTER_KEY`).
- `PORT` — port server (default `8090`).
- Nilai secret disimpan di `.env` lokal dan environment variable Vercel. File `.env` tidak di-commit.

## 6. API

| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/health` | Cek status layanan. Mengembalikan `{"status":"ok"}`. |
| GET | `/api/projects` | Daftar semua proyek, urut `created_at` terbaru. |
| POST | `/api/projects` | Tambah proyek baru. Body: `name`, `description`, `photo_base64`, `firmware_url`, `yolo_model`, `notes`. |
| GET | `/api/projects/{id}` | Detail satu proyek. |
| PUT | `/api/projects/{id}` | Ubah proyek. Body sama dengan POST. |
| DELETE | `/api/projects/{id}` | Hapus proyek (cascade item). |
| GET | `/api/items` | Daftar item. Query `project_id` opsional. |
| POST | `/api/items` | Tambah item baru. Body: `project_id`, `name`, `category`, `quantity`, `unit`, `sku`, `notes`, `ocr_raw_text`, `photo_base64`, `status`. |
| GET | `/api/items/{id}` | Detail satu item. |
| PUT | `/api/items/{id}` | Ubah item. |
| DELETE | `/api/items/{id}` | Hapus item. |
| GET | `/api/ocr/models` | Daftar model Gemini. |
| POST | `/api/ocr/scan` | OCR gambar via Gemini. Body: `model`, `image_base64`, `mime_type`. |
| GET | `/api/ocr/openrouter/models` | Daftar model OpenRouter yang mendukung gambar. |
| POST | `/api/ocr/openrouter/scan` | OCR gambar via OpenRouter. |

Method lain mengembalikan `405 Method Not Allowed`. Body JSON tidak valid mengembalikan `400 Bad Request`.

## 7. Alur Data

1. Server membaca connection string dari environment variable (prioritas `IOT_DATABASE_URL` → `NEON_YOLO_DATABASE_URL` → `DATABASE_URL`).
2. Server terhubung ke Neon dan menjalankan `Ping` saat start.
3. `GET /api/projects` dan `GET /api/items` membaca tabel `iot.projects` / `iot.inventory_items`.
4. `POST /api/items` menyisipkan baris baru dan mengembalikan record yang dibuat.
5. OCR dijalankan melalui endpoint `/api/ocr/*`; teks hasil OCR dapat disimpan ke `ocr_raw_text` item.

## 8. Keamanan

- Jangan commit `.env` atau secret lain ke repositori.
- Secret hanya lewat environment variable.
- Batasi ukuran payload (belum diimplementasikan di kode).

## 9. Kriteria Penerimaan

1. `go build ./...` berhasil.
2. Migration membuat schema `iot` dan tabel `projects`, `inventory_items`.
3. `GET /api/health` mengembalikan `200` dengan `{"status":"ok"}`.
4. CRUD proyek dan item berfungsi dan tersimpan di Neon.
5. OCR Gemini/OpenRouter berfungsi jika API key diset.
6. Web UI dapat membuat proyek, item, dan item dari hasil scan OCR.

## 10. Catatan Implementasi

- Frontend statis di-embed dengan `//go:embed web`.
- OCR prompt sama dengan project warehouse-ocr: ekstrak semua teks dari gambar.
- Nama modul Go: `iot-inventory` (Go 1.27.5).
- Port default `8090` (agar tidak bentrok dengan warehouse-ocr default 8080).
- Pengembangan lanjutan: tambah update parsial, autentikasi, laporan stok, dan sinkron dengan warehouse-ocr.
