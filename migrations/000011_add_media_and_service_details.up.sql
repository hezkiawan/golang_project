ALTER TABLE services
ADD COLUMN description TEXT NOT NULL DEFAULT '',
ADD COLUMN price INTEGER NOT NULL DEFAULT 0 CHECK (price >= 0),
ADD COLUMN duration_minutes INTEGER NOT NULL DEFAULT 60 CHECK (duration_minutes > 0);

CREATE TABLE IF NOT EXISTS service_media (
    id BIGSERIAL PRIMARY KEY,
    service_id BIGINT NOT NULL REFERENCES services (id) ON DELETE CASCADE,
    object_key TEXT UNIQUE NOT NULL,
    media_type TEXT NOT NULL CHECK (
        media_type IN ('image', 'video')
    ),
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_service_media_service_id ON service_media (service_id);

ALTER TABLE users ADD COLUMN avatar_object_key TEXT;