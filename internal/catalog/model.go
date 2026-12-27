package catalog

import "time"

type ServiceMedia struct {
	ID          int64     `json:"id"`
	ServiceID   int64     `json:"service_id"`
	ObjectKey   string    `json:"object_key"`
	MediaType   string    `json:"media_type"` // "image" or "video"
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	URL         string    `json:"url"`
	ExpiresAt   time.Time `json:"expires_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type Service struct {
	ID              int64          `json:"id"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	Price           int            `json:"price"` // in IDR
	DurationMinutes int            `json:"duration_minutes"`
	Media           []ServiceMedia `json:"media"`
}

type ServiceRequest struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	Price           int    `json:"price"`
	DurationMinutes int    `json:"duration_minutes"`
}

// POST /services/:id/media/upload-url body
type MediaUploadURLRequest struct {
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// POST /services/:id/media/upload-url answer
type MediaUploadURLResponse struct {
	ObjectKey string            `json:"object_key"`
	UploadURL string            `json:"upload_url"`
	Fields    map[string]string `json:"fields"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// POST /services/:id/media body (confirms a completed browser POST to GCS)
type AttachMediaRequest struct {
	ObjectKey   string `json:"object_key"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// GET /services/:id/media/:mediaId/resolve answer
type ResolvedMediaResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// error body returned by the handlers
type ErrorResponse struct {
	Error string `json:"error"`
}
