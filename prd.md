# PRD: Warehouse OCR API

**Versi:** 1.3  
**Status:** Aktif  
**Platform:** Web API (Go)  
**Backend:** Go (net/http, `github.com/lib/pq`)  
**Database:** Neon PostgreSQL — schema `yolo`, tabel `warehouse_ocr`  
**Hosting:** Vercel (mode server Go, `main.go` mendengarkan `PORT`)  

## 1. Ringkasan Produk

Warehouse OCR API menyimpan hasil OCR dokumen gudang dan metadata dokumen ke database Neon PostgreSQL.  
Semua data disimpan di schema `yolo`, tabel `warehouse_ocr`.

## 2. Tujuan

1. Menyimpan hasil OCR dan metadata dokumen secara terpusat.
2. Menyediakan API sederhana untuk membaca dan menambah data OCR.
3. Membaca konfigurasi database dari environment variable, bukan dari file yang di-commit.

## 3. Ruang Lingkup

### 3.1 MVP (sudah diimplementasikan)

- Server Go dengan endpoint health check dan data OCR.
- Koneksi ke Neon PostgreSQL lewat `NEON_YOLO_DATABASE_URL` atau `DATABASE_URL`.
- Baca semua data OCR dan tambah data OCR baru.
- Migration SQL untuk membuat tabel `yolo.warehouse_ocr`.
- Deploy ke Vercel.

### 3.2 Di luar MVP

- Update dan hapus data OCR lewat API.
- Detail data OCR per ID.
- Upload file gambar/dokumen dan proses OCR di server.
- UI review dan koreksi hasil OCR.
- Autentikasi dan otorisasi.

## 4. Data dan Model

### 4.1 Schema dan Tabel

- **Schema:** `yolo`
- **Tabel:** `warehouse_ocr`
- **Migration:** `migrations/001_create_warehouse_ocr.sql`

### 4.2 Kolom

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | serial | Primary key |
| `document_number` | text | Nomor dokumen |
| `document_date` | date | Tanggal dokumen |
| `supplier_name` | text | Nama supplier |
| `customer_name` | text | Nama customer |
| `vehicle_number` | text | Nomor kendaraan |
| `ocr_raw_text` | text | Hasil teks OCR mentah |
| `status` | text | `draft`, `needs_review`, atau `validated` (default `draft`) |
| `notes` | text | Catatan |
| `created_at` | timestamptz | Waktu dibuat (default `now()`) |
| `updated_at` | timestamptz | Waktu diubah (default `now()`) |

Index: `idx_yolo_warehouse_ocr_status` pada kolom `status`.

### 4.3 Tabel Parser

- **Tabel:** `yolo.ocr_parsers`
- **Migration:** `migrations/002_create_ocr_parsers.sql`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | serial | Primary key |
| `name` | text | Nama parser (unik) |
| `description` | text | Deskripsi (opsional) |
| `schema` | jsonb | Skema parser dalam JSON |
| `created_at` | timestamptz | Waktu dibuat |
| `updated_at` | timestamptz | Waktu diubah |

Index unik: `idx_yolo_ocr_parsers_name` pada kolom `name`.

## 5. Konfigurasi

- `NEON_YOLO_DATABASE_URL` — connection string Neon utama.
- `DATABASE_URL` — fallback jika `NEON_YOLO_DATABASE_URL` kosong.
- `GEMINI_API_KEY` — API key Gemini (fallback `GOOGLE_API_KEY`).
- `OPENROUTER_API_KEY` — API key OpenRouter (fallback `OPENROUTER_KEY`).
- `PORT` — port server (default `8080`).
- Nilai secret disimpan di `.env` lokal dan environment variable Vercel. File `.env` tidak di-commit.

## 6. API

| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/health` | Cek status layanan. Mengembalikan `{"status":"ok"}`. |
| GET | `/api/ocr` | Daftar semua data OCR, urut `created_at` terbaru. Mengembalikan array JSON. |
| POST | `/api/ocr` | Menambah data OCR baru. Body JSON. `status` default `draft`. Mengembalikan record yang dibuat. |
| GET | `/api/ocr/models` | Daftar model Gemini yang tersedia. Mengembalikan `{"configured","models"}`. |
| POST | `/api/ocr/scan` | OCR gambar via Gemini. Body: `model`, `image_base64`, `mime_type`. Mengembalikan `{"text","model"}`. |
| GET | `/api/ocr/openrouter/models` | Daftar model OpenRouter yang mendukung gambar. Mengembalikan `{"configured","models"}`. |
| POST | `/api/ocr/openrouter/scan` | OCR gambar via OpenRouter. Body: `model`, `image_base64`, `mime_type`. Mengembalikan `{"text","model"}`. |
| GET | `/api/parsers` | Daftar skema parser. |
| POST | `/api/parsers` | Tambah parser. Body: `name`, `description`, `schema` (JSON valid). `201` saat berhasil. |
| GET | `/api/parsers/{id}` | Detail satu parser. |
| PUT | `/api/parsers/{id}` | Ubah parser. Body sama dengan POST. |
| DELETE | `/api/parsers/{id}` | Hapus parser. |

Web UI menyediakan menu **Parser** untuk CRUD skema parser.

Method lain mengembalikan `405 Method Not Allowed`. Body JSON tidak valid mengembalikan `400 Bad Request`.

## 7. Alur Data

1. Server membaca connection string dari environment variable.
2. Server terhubung ke Neon dan menjalankan `Ping` saat start.
3. `GET /api/ocr` membaca tabel `yolo.warehouse_ocr`.
4. `POST /api/ocr` menyisipkan baris baru dan mengembalikan `id`, `status`, `created_at`, `updated_at`.

## 8. Keamanan

- Jangan commit `.env` atau secret lain ke repositori.
- Secret hanya lewat environment variable.
- Batasi ukuran payload (belum diimplementasikan di kode).

## 9. Kriteria Penerimaan

1. `go build ./...` berhasil.
2. Migration membuat tabel `yolo.warehouse_ocr`.
3. `GET /api/health` mengembalikan `200` dengan `{"status":"ok"}`.
4. `GET /api/ocr` mengembalikan daftar data dari tabel.
5. `POST /api/ocr` menyimpan data baru dan mengembalikannya.
6. API dapat diakses di URL Vercel production.

## 10. Catatan Implementasi

- Endpoint `/api/ocr` hanya menerima `GET` dan `POST` saat ini.
- Tool bantu di `cmd/`: `dbup` (migration), `dbinfo` (struktur tabel), `dblist` (daftar tabel), `dbcreate` (uji hak akses).
