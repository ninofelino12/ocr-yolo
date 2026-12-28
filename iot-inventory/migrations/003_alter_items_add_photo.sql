-- migrations/003_alter_items_add_photo.sql
ALTER TABLE iot.inventory_items
  ADD COLUMN IF NOT EXISTS photo_base64 text;
