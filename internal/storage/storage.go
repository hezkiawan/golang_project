package storage

import (
	"context"
	"os"
	"strconv"
	"time"
)

const (
	DefaultDownloadTTL = 15 * time.Minute
	UploadURLTTL       = 5 * time.Minute
	MaxServiceMedia    = 5
)

// MediaStore abstracts private object storage (real GCS today, mockable in tests).
type MediaStore interface {
	SignUploadURL(ctx context.Context, objectKey string, contentType string, ttl time.Duration) (url string, expiresAt time.Time, err error)
	SignDownloadURL(ctx context.Context, objectKey string, ttl time.Duration) (url string, expiresAt time.Time, err error)
	DeleteObject(ctx context.Context, objectKey string) error
	Close() error
}

// DownloadTTLFromEnv reads MEDIA_URL_TTL_SECONDS (default 15m)
func DownloadTTLFromEnv() time.Duration {
	// get TTL from .env and turn to int
	sec, err := strconv.Atoi(os.Getenv("MEDIA_URL_TTL_SECONDS"))

	// validate TTL it must be more that 10 seconds and less thatn 7 days
	if err != nil || sec < 10 || sec >  7*24*3600 {
		return DefaultDownloadTTL
	}

	return time.Duration(sec) * time.Second
}
