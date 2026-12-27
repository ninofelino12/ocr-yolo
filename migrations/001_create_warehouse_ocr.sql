-- migrations/001_create_warehouse_ocr.sql
-- Schema: yolo
-- Table: warehouse_ocr

CREATE TABLE IF NOT EXISTS yolo.warehouse_ocr (
    id              serial PRIMARY KEY,
    document_number text,
    document_date   date,
    supplier_name   text,
    customer_name   text,
    vehicle_number  text,
    ocr_raw_text    text,
    status          text NOT NULL DEFAULT 'draft'
                                CHECK (status IN ('draft', 'needs_review', 'validated')),
    notes           text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_yolo_warehouse_ocr_status ON yolo.warehouse_ocr(status);
