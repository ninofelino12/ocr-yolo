-- migrations/002_alter_projects_add_details.sql
ALTER TABLE iot.projects
  ADD COLUMN IF NOT EXISTS photo_base64 text,
  ADD COLUMN IF NOT EXISTS firmware_url text,
  ADD COLUMN IF NOT EXISTS yolo_model text,
  ADD COLUMN IF NOT EXISTS notes text;
