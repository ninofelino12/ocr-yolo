-- migrations/002_create_ocr_parsers.sql
-- Schema: yolo
-- Table: ocr_parsers

CREATE TABLE IF NOT EXISTS yolo.ocr_parsers (
    id          serial PRIMARY KEY,
    name        text NOT NULL,
    description text,
    schema      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_yolo_ocr_parsers_name ON yolo.ocr_parsers(name);
