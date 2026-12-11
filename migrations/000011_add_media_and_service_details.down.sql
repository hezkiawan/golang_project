-- Remove avatar column on users
ALTER TABLE users DROP COLUMN avatar_object_key;

-- Remove index on service_media_table
DROP INDEX IF EXISTS idx_service_media_service_id;

-- Remove service_media table
DROP TABLE IF EXISTS service_media;

-- Remove added columns from services
ALTER TABLE services
DROP COLUMN duration_minutes,
DROP COLUMN price,
DROP COLUMN description;