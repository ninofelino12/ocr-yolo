# Warehouse OCR API (Schema YOLO, Table OCR)

Backend Go yang menyimpan hasil OCR ke database Neon PostgreSQL dalam schema `yolo` dan tabel `warehouse_ocr`.

## Persiapan

1. Salin `.env.example` menjadi `.env`.
2. Isi `NEON_YOLO_DATABASE_URL` dengan connection string Neon PostgreSQL Anda.

Contoh `.env`:

```
NEON_YOLO_DATABASE_URL=postgresql://user:password@host/dbname?sslmode=require&channel_binding=require
# GEMINI_API_KEY=
# OPENROUTER_API_KEY=
# PORT=8080
```

## Struktur Project

```
warehouse-ocr/
├── cmd/
│   ├── dbup/
│   │   └── main.go       # migrasi database
│   ├── dbinfo/
│   │   └── main.go       # melihat struktur tabel
│   ├── dblist/
│   │   └── main.go       # melihat daftar tabel
│   └── dbcreate/
│       └── main.go       # uji hak akses tabel
├── migrations/
│   └── 001_create_warehouse_ocr.sql
├── go.mod
├── main.go
├── .env.example
└── README.md
```

## Menjalankan Migration

Build dan jalankan migrasi:

```bash
go build -o cmd/dbup/dbup ./cmd/dbup
env -i NEON_YOLO_DATABASE_URL="$NEON_YOLO_DATABASE_URL" ./cmd/dbup/dbup
```

atau sesuai environment Anda.

## Menjalankan Server

```bash
go build -o warehouse-ocr-yolo .
./warehouse-ocr-yolo
```

Server listening pada port yang dapat dikonfigurasi dengan variabel `PORT` (default: 8080).

## API

- `GET /api/health` — status layanan.
- `GET /api/ocr` — daftar data OCR.
- `POST /api/ocr` — membuat data OCR baru.
- `GET /api/ocr/models` — daftar model Gemini.
- `POST /api/ocr/scan` — OCR gambar via Gemini.
- `GET /api/ocr/openrouter/models` — daftar model OpenRouter yang mendukung gambar.
- `POST /api/ocr/openrouter/scan` — OCR gambar via OpenRouter.
- `GET/POST /api/parsers` — daftar dan tambah skema parser.
- `GET/PUT/DELETE /api/parsers/{id}` — detail, ubah, dan hapus skema parser.

Skema parser berbentuk JSON dan disimpan di tabel `yolo.ocr_parsers`.

Data dikirim dan diterima dalam format JSON.

## Web UI

Buka `/` di browser. UI mendukung ambil foto, OCR (Gemini, OpenRouter, atau Tesseract di perangkat), simpan lokal, dan sinkronisasi ke server.

## Verifikasi Koneksi

Setelah menjalankan server, cek kesehatan layanan:

```bash
curl http://localhost:8080/api/health
```

Jika terhubung ke Neon dengan benar, server akan mencetak:

```
Connected to Neon (yolo/warehouse_ocr)
```

## Catatan

- Konfigurasi database dibaca dari environment variable.
- Gunakan schema `yolo` dan tabel `warehouse_ocr` untuk penyimpanan hasil OCR.
- Jangan commit file `.env` ke repositori.
