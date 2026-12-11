package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/storage"
)

type GCSStore struct {
	Client *storage.Client
	Bucket string
}

// NewGCSStore creates a GCS client using GOOGLE_APPLICATION_CREDENTIALS (same JSON as Firebase).
func NewGCSStore(ctx context.Context, bucket string) (*GCSStore, error) {
	if bucket == "" {
		return nil, errors.New("GCS_BUCKET_NAME must be set in .env")
	}
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("gcs client init: %w", err)
	}
	return &GCSStore{Client: client, Bucket: bucket}, nil
}

// SignUploadURL creates a short-lived V4 Signed PUT URL bound to one objectKey + Content-Type.
func (s *GCSStore) SignUploadURL(ctx context.Context, objectKey string, contentType string, ttl time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl)

	// create the signed URL for method put
	url, err := s.Client.Bucket(s.Bucket).SignedURL(objectKey, &storage.SignedURLOptions{
		Scheme:      storage.SigningSchemeV4,
		Method:      http.MethodPut,
		ContentType: contentType,
		Expires:     expiresAt,
	})
	if err != nil {
		return "", time.Time{}, err
	}

	return url, expiresAt, nil
}

// SignDownloadURL creates a short-lived V4 Signed GET URL for displaying private media.
func (s *GCSStore) SignDownloadURL(ctx context.Context, objectKey string, ttl time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl)

	// create the signed url for method get
	url, err := s.Client.Bucket(s.Bucket).SignedURL(objectKey, &storage.SignedURLOptions{
		Scheme:  storage.SigningSchemeV4,
		Method:  http.MethodGet,
		Expires: expiresAt,
	})
	if err != nil {
		return "", time.Time{}, err
	}

	return url, expiresAt, nil
}

// DeleteObject removes an object from the private bucket (idempotent: ignores ErrObjectNotExist).
func (s *GCSStore) DeleteObject(ctx context.Context, objectKey string) error {
	// delete the object from the bucket
	err := s.Client.Bucket(s.Bucket).Object(objectKey).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

func (s *GCSStore) Close() error {
	return s.Client.Close()
}
