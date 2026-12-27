# PRD: Warehouse OCR Sinkronisasi ke Neon (Schema YOLO, Table OCR)

**Versi:** 1.0  
**Status:** Draft  
**Platform:** Web application (Go backend)  
**Backend:** Go (Golang)  
**Database:** Neon PostgreSQL — schema `yolo`, table `ocr`  
**Konfigurasi:** `.env` (disinkronkan dari lingkungan production)  

## 1. Ringkasan Produk

Aplikasi ini menyimpan hasil OCR dan metadata dokumen ke backend Go yang terhubung ke database Neon PostgreSQL.  
Data disinkronkan dari `.env` ke koneksi database, menggunakan schema `yolo` dan tabel `ocr`.

## 2. Tujuan

1. Menyimpan hasil OCR dan metadata dokumen secara terpusat.
2. Menggunakan `.env` untuk konfigurasi koneksi database.
3. Menyinkronkan data ke schema `yolo`, tabel `ocr` di Neon PostgreSQL.

## 3. Ruang Lingkup

### 3.1 MVP

- Backend Go menyediakan API dasar.
- Konfigurasi database dibaca dari `.env`.
- Schema `yolo` dan tabel `ocr` digunakan untuk penyimpanan OCR.
- Operasi CRUD untuk data OCR.

### 3.2 Di luar MVP

- Sinkronisasi dua arah.
- UI review dan koreksi hasil OCR.

## 4. Data dan Model

### 4.1 Schema dan Tabel

- **Schema:** `yolo`
- **Tabel:** `ocr`

Tabel `ocr` menyimpan hasil OCR dari dokumen.

### 4.2 Kolom yang disarankan

- `id` — primary key
- `document_number`
- `document_date`
- `supplier_name`
- `customer_name`
- `vehicle_number`
- `ocr_raw_text`
- `status`
- `created_at`
- `updated_at`

## 5. Koneksi Database

- Gunakan `DATABASE_URL` atau `NEON_YOLO_DATABASE_URL` dari `.env`.
- Koneksi database harus disinkronkan dengan konfigurasi di `.env`.
- Gunakan environment variable untuk kredensial dan connection string.

Dari `.env`:
- `DATABASE_URL=postgresql://neondb_owner:...@ep-floral-fire-.../neondb`
- `NEON_YOLO_DATABASE_URL=postgresql://neondb_owner:...@ep-divine-silence-.../neondb`

## 6. Alur Data

1. Backend Go membaca environment variable dari `.env`.
2. Aplikasi terhubung ke database Neon menggunakan connection string.
3. Data OCR disimpan ke schema `yolo`, tabel `ocr`.
4. Hasil query dan operasi CRUD menggunakan schema dan tabel yang ditentukan.

## 7. API Awal

- `GET /api/ocr` — daftar data OCR.
- `POST /api/ocr` — menyimpan data OCR.
- `GET /api/ocr/{id}` — detail data OCR.
- `PUT /api/ocr/{id}` — memperbarui data OCR.
- `DELETE /api/ocr/{id}` — menghapus data OCR.

## 8. Keamanan

- Jangan commit `.env` ke repositori.
- Gunakan environment variable untuk secret.
- Validasi input dan batasi ukuran payload.

## 9. Kriteria Penerimaan

1. Backend Go dapat membaca konfigurasi dari `.env`.
2. Koneksi ke Neon database berhasil menggunakan schema `yolo`.
3. Data OCR dapat disimpan dan dibaca dari tabel `ocr`.
4. API dasar dapat diakses dan berfungsi.

---

**Catatan:**  
PRD ini berfokus pada penyimpanan hasil OCR dengan schema `yolo` dan tabel `ocr` di Neon PostgreSQL.  
Konfigurasi koneksi berasal dari `.env` yang disinkronkan dari environment production yang tersedia.
