# Warehouse OCR API (Schema YOLO, Table OCR)

Backend Go yang menyimpan hasil OCR ke database Neon PostgreSQL dalam schema `yolo` dan tabel `warehouse_ocr`.

## Struktur Monorepo

Repo ini adalah **monorepo**: satu repositori berisi beberapa aplikasi (sub-project) yang masing-masing punya modul Go dan web sendiri.

- `warehouse-ocr/` (root): aplikasi utama Warehouse OCR (port default 8080).
- `iot-inventory/`: aplikasi IoT Inventory terpisah (port default 8090).

Setiap sub-project punya `go.mod`, migrasi, dan folder `web/` sendiri. Database Neon yang sama dipakai bersama (schema berbeda: `yolo` untuk warehouse, `iot` untuk inventory).

## Cara Pemakaian Monorepo

1. Clone repo:
   ```bash
   git clone https://github.com/ninofelino12/ocr-yolo.git
   cd ocr-yolo
   ```
2. Isi `.env` di root (atau di sub-project) dengan `DATABASE_URL` / `NEON_YOLO_DATABASE_URL`.
3. Jalankan Warehouse OCR:
   ```bash
   ./run.sh            # jika tersedia, atau go run .
   ```
4. Jalankan IoT Inventory:
   ```bash
   ./run-iot-inventory.sh
   ```
5. Push perubahan hanya folder IoT Inventory:
   ```bash
   ./push-iot-inventory.sh "pesan commit"
   ```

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
ocr-yolo/ (monorepo)
├── cmd/ ...                   # Warehouse OCR
├── migrations/
├── main.go
├── iot-inventory/            # sub-project IoT Inventory
│   ├── cmd/dbup/
│   ├── migrations/
│   ├── web/
│   ├── main.go
│   ├── .env.example
│   └── README.md
├── run-iot-inventory.sh       # build & run IoT Inventory
├── push-iot-inventory.sh      # push folder IoT Inventory ke GitHub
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

Contoh skema parser:

```json
{
  "fields": {
    "document_number": "No\\.?\\s*[:.]?\\s*([A-Z0-9/-]+)",
    "document_date": "Tanggal\\s*:?\\s*([0-9]{2}[/-][0-9]{2}[/-][0-9]{4})",
    "supplier_name": { "regex": "Supplier\\s*:?\\s*(.+)", "label": "Nama Supplier" }
  }
}
```

Di halaman preview OCR, pilih **Jenis Parser**. Hasil parser tampil di field terpisah dan ikut tersimpan saat sinkron.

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
