-- migrations/001_create_iot_inventory.sql
-- Schema: iot
-- Tables: projects, inventory_items

CREATE SCHEMA IF NOT EXISTS iot;

CREATE TABLE IF NOT EXISTS iot.projects (
    id          serial PRIMARY KEY,
    name        text NOT NULL,
    description text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS iot.inventory_items (
    id          serial PRIMARY KEY,
    project_id  int REFERENCES iot.projects(id) ON DELETE CASCADE,
    name        text NOT NULL,
    category    text,
    quantity    int NOT NULL DEFAULT 0,
    unit        text,
    sku         text,
    notes       text,
    ocr_raw_text text,
    status      text NOT NULL DEFAULT 'draft'
                CHECK (status IN ('draft', 'needs_review', 'validated')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iot_inventory_project ON iot.inventory_items(project_id);
CREATE INDEX IF NOT EXISTS idx_iot_inventory_status ON iot.inventory_items(status);
