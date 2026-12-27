package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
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
// func (s *GCSStore) SignUploadURL(ctx context.Context, objectKey string, contentType string, ttl time.Duration) (string, time.Time, error) {
// 	expiresAt := time.Now().Add(ttl)

// 	// create the signed URL for method put
// 	url, err := s.Client.Bucket(s.Bucket).SignedURL(objectKey, &storage.SignedURLOptions{
// 		Scheme:      storage.SigningSchemeV4,
// 		Method:      http.MethodPut,
// 		ContentType: contentType,
// 		Expires:     expiresAt,
// 	})
// 	if err != nil {
// 		return "", time.Time{}, err
// 	}

// 	return url, expiresAt, nil
// }

// SignUploadPostPolicy creates a short-lived V4 Signed POST Policy
// enforcing Content-Type and maximum upload size.
func (s *GCSStore) SignUploadPostPolicy(ctx context.Context, objectKey string, contentType string, maxBytes int64, ttl time.Duration) (UploadPostPolicy, error) {
	if maxBytes <= 0 {
		return UploadPostPolicy{}, errors.New("maxBytes must be greater than 0")
	}

	expiresAt := time.Now().Add(ttl)

	// previously with SIGNED POST POLICY its URL only now sign / generate URL + Fields
	policy, err := s.Client.Bucket(s.Bucket).GenerateSignedPostPolicyV4(
		objectKey,
		&storage.PostPolicyV4Options{
			Expires: expiresAt,
			Fields: &storage.PolicyV4Fields{
				ContentType: contentType,
			},
			// with POST POLICIES we can enforce conditions
			Conditions: []storage.PostPolicyV4Condition{
				storage.ConditionContentLengthRange(1, uint64(maxBytes)),
			},
		},
	)
	if err != nil {
		return UploadPostPolicy{}, err
	}

	return UploadPostPolicy{
		URL:       policy.URL,
		Fields:    policy.Fields,
		ExpiresAt: expiresAt,
	}, nil
}

// check media file size from gcs and its actual detected content type 
func (s *GCSStore) InspectObject(ctx context.Context, objectKey string) (ObjectInfo, error) {
	// get the object, but this is just handle no network request
	obj := s.Client.Bucket(s.Bucket).Object(objectKey)

	// network request for the boject metadata
	attrs, err := obj.Attrs(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return ObjectInfo{}, ErrObjectNotFound
	}
	if err != nil {
		return ObjectInfo{}, err
	}

	// Check if object empty. Avoid GCS 416 when attempting a range read on an empty object.
	if attrs.Size <= 0 {
		return ObjectInfo{
			SizeBytes:           0,
			DetectedContentType: "",
		}, nil
	}

	// read only 512 bytes. NewRangeReader() returns a storage reader
	rc, err := obj.NewRangeReader(ctx, 0, InspectHeaderBytes)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer rc.Close()


	// get the file bytes
	head, err := io.ReadAll(rc)
	if err != nil {
		return ObjectInfo{}, err
	}

	// detect the real object type
	return ObjectInfo{
		SizeBytes:           attrs.Size,
		DetectedContentType: DetectMediaContentType(head),
	}, nil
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
